package oidc

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// freshLogin is how old the sign-in at the provider may be when a person confirms who they are.
const freshLogin = 5 * time.Minute

// ErrNoAuthTime tells that the ID token does not say when the person signed in (auth_time), so nobody can tell
// whether the provider has asked again.
var ErrNoAuthTime = errors.New("oidc: the ID token has no auth_time")

// Flow is what stays on the server between the way to the provider and the way back.
type Flow struct {
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"` // of PKCE
	// Confirm: a signed in person proves again who they are; nobody is signed in or created.
	Confirm bool `json:"confirm"`
}

// Identity is who the provider says has signed in.
type Identity struct {
	Issuer, Subject     string
	Email               string // empty if the provider has not told a usable one
	EmailVerified       bool
	FirstName, LastName string
}

// AuthURL is where the browser goes to sign in.
func (s Settings) AuthURL(ctx context.Context, state string, flow Flow) (string, error) {
	provider, _, err := Discover(ctx, s.Issuer)
	if err != nil {
		return "", err
	}
	options := []oauth2.AuthCodeOption{oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier)}
	if flow.Confirm {
		// The person has to sign in again, whatever session the provider has.
		options = append(options, oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
	}
	return s.client(provider).AuthCodeURL(state, options...), nil
}

// Identify turns the code of the way back into who has signed in. It checks the signature of the ID
// token, its issuer, audience, expiry and nonce.
func (s Settings) Identify(ctx context.Context, flow Flow, code string) (Identity, error) {
	provider, ctx, err := Discover(ctx, s.Issuer)
	if err != nil {
		return Identity{}, err
	}
	token, err := s.client(provider).Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("oidc: exchange the code: %w", err)
	}
	raw, _ := token.Extra("id_token").(string)
	idToken, err := provider.VerifierContext(ctx, &oidc.Config{ClientID: s.ClientID}).Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("oidc: check the ID token: %w", err)
	}
	if idToken.Nonce != flow.Nonce {
		return Identity{}, errors.New("oidc: the ID token has another nonce")
	}
	var claims struct {
		Email      string `json:"email"`
		Verified   any    `json:"email_verified"` // some providers send a string
		GivenName  string `json:"given_name"`
		FamilyName string `json:"family_name"`
		Name       string `json:"name"`
		Party      string `json:"azp"`
		AuthTime   int64  `json:"auth_time"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("oidc: read the ID token: %w", err)
	}
	// A token for several clients names the one that has asked for it.
	if claims.Party != s.ClientID && (claims.Party != "" || len(idToken.Audience) > 1) {
		return Identity{}, errors.New("oidc: the ID token is for another client")
	}
	if idToken.Subject == "" {
		return Identity{}, errors.New("oidc: the ID token has no subject")
	}
	if flow.Confirm {
		// A provider that keeps quiet may have confirmed from its own session.
		if claims.AuthTime == 0 {
			return Identity{}, ErrNoAuthTime
		}
		if time.Since(time.Unix(claims.AuthTime, 0)) > freshLogin {
			return Identity{}, errors.New("oidc: the provider has not asked the person to sign in again")
		}
	}

	id := Identity{
		Issuer:        idToken.Issuer,
		Subject:       idToken.Subject,
		Email:         address(claims.Email),
		EmailVerified: claims.Verified == true || claims.Verified == "true",
		FirstName:     claims.GivenName,
		LastName:      claims.FamilyName,
	}
	if id.FirstName == "" && id.LastName == "" {
		id.FirstName, id.LastName, _ = strings.Cut(strings.TrimSpace(claims.Name), " ")
	}
	if id.FirstName == "" && id.LastName == "" {
		id.FirstName, _, _ = strings.Cut(id.Email, "@")
	}
	id.FirstName, id.LastName = name(id.FirstName), name(id.LastName)
	return id, nil
}

func (s Settings) client(provider *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     s.ClientID,
		ClientSecret: s.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  RedirectURL(),
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}
}

// address is the email in lower case, or nothing if it is not a plain address.
func address(email string) string {
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > 255 {
		return ""
	}
	return strings.ToLower(email)
}

// name cuts a name to what the profile takes: at most 100 characters, and none that a name may not
// have.
func name(text string) string {
	text = strings.Map(func(r rune) rune {
		if webutil.UnsafeName(string(r)) {
			return -1
		}
		return r
	}, text)
	runes := []rune(strings.TrimSpace(text))
	return string(runes[:min(len(runes), 100)])
}
