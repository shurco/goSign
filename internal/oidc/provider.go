// Package oidc signs people in through the OpenID Connect provider of the server. There is one
// provider, and its settings are read at every use, so a change needs no restart.
package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/logging"
)

const (
	// SettingKey is the key of the settings in the setting table, and their category.
	SettingKey = "oidc"
	// timeout is how long the provider has for one answer.
	timeout = 10 * time.Second
)

// Settings are what the administrator of the server has entered. The secret is encrypted in the
// database.
type Settings struct {
	Issuer         string                  `json:"issuer"`
	ClientID       string                  `json:"client_id"`
	ClientSecret   string                  `json:"client_secret"`
	ButtonLabel    string                  `json:"button_label"`
	AllowedDomains []string                `json:"allowed_domains"`
	AutoCreate     bool                    `json:"auto_create"`
	DefaultRole    models.OrganizationRole `json:"default_role"`
	OrganizationID string                  `json:"organization_id"`
	TrustEmail     bool                    `json:"trust_email"`
	PasswordLogin  bool                    `json:"password_login"`
}

// Load reads the settings. Without any, there is no provider and passwords work.
func Load(ctx context.Context) (Settings, error) {
	s := Settings{DefaultRole: models.OrganizationRoleMember, PasswordLogin: true}
	stored, err := queries.NewSettingQueries(queries.DB.Pool).GetGlobalSetting(ctx, SettingKey)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return s, nil
	case errors.Is(err, queries.ErrSecretUnreadable):
		// The secret is empty then, and the provider refuses it: the rest still holds.
		logging.Log.Warn().Err(err).Send()
	case err != nil:
		return s, err
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return s, fmt.Errorf("oidc: read the settings: %w", err)
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, fmt.Errorf("oidc: read the settings: %w", err)
	}
	return s, nil
}

// Enabled tells whether people can sign in through the provider.
func (s Settings) Enabled() bool {
	return s.Issuer != "" && s.ClientID != ""
}

// PasswordAllowed tells whether somebody may sign in with a password. The administrator of the
// server always may, so that a broken provider does not lock everybody out.
func (s Settings) PasswordAllowed(serverAdmin bool) bool {
	return serverAdmin || s.PasswordLogin || !s.Enabled()
}

// AllowsDomain tells whether the address is in one of the domains of the settings.
func (s Settings) AllowsDomain(email string) bool {
	_, domain, found := strings.Cut(email, "@")
	return found && slices.ContainsFunc(s.AllowedDomains, func(allowed string) bool {
		return strings.EqualFold(allowed, domain)
	})
}

// RedirectURL is the address the provider sends people back to. It is registered with the provider.
func RedirectURL() string {
	return config.Data().AppLink("/v1/auth/oidc/callback")
}

// CheckIssuer refuses an address that is not one of a provider. The secret of the client and the
// codes go to it, so it is https, except on the machine of the server itself.
func CheckIssuer(issuer string) error {
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("enter the address of the provider, like https://id.example.com/realms/acme")
	}
	local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return errors.New("the address of the provider starts with https://")
	}
	return nil
}

// Discover reads what the provider tells about itself. The context it returns goes to every further
// request to the provider: it has their time limit.
func Discover(ctx context.Context, issuer string) (*oidc.Provider, context.Context, error) {
	ctx = oidc.ClientContext(ctx, &http.Client{Timeout: timeout})
	// ponytail: read again at every sign-in, cache it if sign-ins become many or the provider slow
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, ctx, fmt.Errorf("oidc: read the provider: %w", err)
	}
	return provider, ctx, nil
}
