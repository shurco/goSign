package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

// A new person of an allowed domain gets an account without a password, in the organization of the
// settings. The next sign-in finds them by issuer and subject.
func TestOIDC_Login(t *testing.T) {
	app, idp := oidcApp(t, map[string]any{"auto_create": true, "allowed_domains": []string{"acme.test"}})
	org := app.organization(t, models.OrganizationRoleViewer)
	app.setOIDC(t, map[string]any{"organization_id": org, "default_role": "viewer"})

	first := sessionFrom(t, app.oidcSignIn(t, idp, person("s-1", "Ann@Acme.test")))
	got := app.profile(t, first)
	if got.User.Email != "ann@acme.test" || got.User.HasPassword {
		t.Errorf("user = %+v, want ann@acme.test without a password", got.User)
	}
	if got.User.OIDC == nil || got.User.OIDC.Label != oidcLabel || got.User.OIDC.Email != "ann@acme.test" {
		t.Errorf("link = %+v", got.User.OIDC)
	}
	assertOrganization(t, first, org)
	app.assertAlive(t, "session through the provider", first)
	if app.number(t, `SELECT count(*) FROM session WHERE method = 'oidc' AND user_id = $1`, got.User.ID) != "1" {
		t.Error("the session is not of the method oidc")
	}
	if app.number(t, `SELECT count(*) FROM "user" WHERE id = $1 AND password IS NULL AND email_verified`, got.User.ID) != "1" {
		t.Error("the user has a password or an unconfirmed address")
	}
	// Who has no password does not sign in with one.
	assertAnswer(t, "password sign-in", app.trySignIn(t, "ann@acme.test", "anything"), http.StatusBadRequest, "invalid_credentials")

	// Another address at the provider, the same subject.
	second := sessionFrom(t, app.oidcSignIn(t, idp, person("s-1", "ann.lee@acme.test")))
	if again := app.profile(t, second); again.User.ID != got.User.ID || again.User.Email != "ann@acme.test" || again.User.OIDC.Email != "ann.lee@acme.test" {
		t.Errorf("second sign-in = %+v %+v", again.User, again.User.OIDC)
	}
}

func TestOIDC_LinksByVerifiedEmail(t *testing.T) {
	app, idp := oidcApp(t, nil)
	s := sessionFrom(t, app.oidcSignIn(t, idp, person("s-1", testutil.User1.Email)))
	if got := app.profile(t, s); got.User.ID != testutil.User1.ID || !got.User.HasPassword || got.User.OIDC == nil {
		t.Errorf("user = %+v, want user1 with the password and the link", got.User)
	}
	app.signIn(t, testutil.User1.Email, "user123")
}

// Whoever has signed up with the address of somebody else keeps no way in after the owner of the
// address comes through the provider.
func TestOIDC_LinkDropsPasswordOfUnconfirmedAccount(t *testing.T) {
	app, idp := oidcApp(t, nil)
	app.exec(t, `UPDATE "user" SET email_verified = false WHERE id = $1`, testutil.User1.ID)

	s := sessionFrom(t, app.oidcSignIn(t, idp, person("s-1", testutil.User1.Email)))
	if got := app.profile(t, s); got.User.ID != testutil.User1.ID || got.User.HasPassword {
		t.Errorf("user = %+v, want user1 without the password", got.User)
	}
	assertAnswer(t, "the password of before", app.trySignIn(t, testutil.User1.Email, "user123"), http.StatusBadRequest, "invalid_credentials")
	if app.number(t, `SELECT count(*) FROM session WHERE user_id = $1 AND revoked_at IS NULL AND method = 'password'`, testutil.User1.ID) != "0" {
		t.Error("the sessions of before work")
	}
}

func TestOIDC_UnverifiedEmailNotLinked(t *testing.T) {
	app, idp := oidcApp(t, nil)
	claims := person("s-1", testutil.User1.Email)
	claims["email_verified"] = false

	page, values, _ := app.oidcReturn(t, idp, claims)
	assertRefused(t, "unverified address", "email_unverified", page, values)
	if app.number(t, `SELECT count(*) FROM user_identity`) != "0" {
		t.Error("the account is linked")
	}

	app.setOIDC(t, map[string]any{"trust_email": true})
	sessionFrom(t, app.oidcSignIn(t, idp, claims))
}

// Without auto_create or outside the domains only an invited person gets an account.
func TestOIDC_DomainNotAllowed(t *testing.T) {
	app, idp := oidcApp(t, map[string]any{"auto_create": true, "allowed_domains": []string{"acme.test"}})

	page, values, _ := app.oidcReturn(t, idp, person("s-1", "ann@other.test"))
	assertRefused(t, "another domain", "invitation_required", page, values)
	app.setOIDC(t, map[string]any{"auto_create": false})
	page, values, _ = app.oidcReturn(t, idp, person("s-2", "ann@acme.test"))
	assertRefused(t, "nobody is created", "invitation_required", page, values)
	if app.number(t, `SELECT count(*) FROM "user" WHERE email LIKE 'ann@%'`) != "0" {
		t.Error("an account was created")
	}

	org := app.organization(t, models.OrganizationRoleViewer)
	app.exec(t, `INSERT INTO organization_invitation (organization_id, email, token_hash, expires_at, invited_by_id)
		VALUES ($1, 'ann@other.test', 'h', now() + interval '1 day', $2)`, org, testutil.User1.ID)
	s := sessionFrom(t, app.oidcSignIn(t, idp, person("s-1", "ann@other.test")))
	// The invitation is accepted by its link, not by the sign-in.
	if app.number(t, `SELECT count(*) FROM organization_member WHERE organization_id = $1 AND user_id = $2`, org, app.profile(t, s).User.ID) != "0" {
		t.Error("the person is in the organization without accepting")
	}
}

func TestOIDC_KeepsTwoFactor(t *testing.T) {
	app, idp := oidcApp(t, nil)
	secret, _ := app.enableTwoFactor(t, app.signIn(t, testutil.User1.Email, "user123"))

	got := app.oidcSignIn(t, idp, person("s-1", testutil.User1.Email))
	var data struct {
		TwoFactor bool   `json:"two_factor"`
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(got.Data, &data); got.status != http.StatusOK || err != nil || !data.TwoFactor || data.Challenge == "" || refreshCookie(got.header) != nil {
		t.Fatalf("sign-in with 2FA: %d %s, want a challenge and no session", got.status, got.body)
	}
	s := sessionFrom(t, app.answerChallenge(t, data.Challenge, totpCodeAt(t, secret, 1)))
	app.assertAlive(t, "after the code", s)
	if app.number(t, `SELECT count(*) FROM session WHERE method = 'oidc' AND user_id = $1`, testutil.User1.ID) != "1" {
		t.Error("the session is not of the method oidc")
	}
}

// With sign-in by password off only the administrator of the server uses one.
func TestOIDC_PasswordLoginOff(t *testing.T) {
	app, _ := oidcApp(t, map[string]any{"password_login": false})

	assertAnswer(t, "a user", app.trySignIn(t, testutil.User1.Email, "user123"), http.StatusBadRequest, "invalid_credentials")
	app.signIn(t, testutil.AdminUser.Email, "admin123")
	if got := app.send(t, auth{}, http.MethodGet, "/v1/auth/methods", ""); string(got.Data) != `{"password":false,"oidc":{"label":"Acme ID"}}` {
		t.Errorf("methods = %s", got.Data)
	}

	// Without a provider passwords work for everybody.
	app.setOIDC(t, map[string]any{"issuer": ""})
	app.signIn(t, testutil.User1.Email, "user123")
	if got := app.send(t, auth{}, http.MethodGet, "/v1/auth/methods", ""); string(got.Data) != `{"password":true}` {
		t.Errorf("methods = %s", got.Data)
	}
}

// Another subject with the address of a linked account may be another person, who has got the address
// of somebody gone. The owner hears of the first link.
func TestOIDC_SecondSubjectNotLinked(t *testing.T) {
	app, idp := oidcApp(t, nil)
	mail := app.useMail(t)
	sessionFrom(t, app.oidcSignIn(t, idp, person("s-1", testutil.User1.Email)))
	if got := mail.One(t, testutil.User1.Email); got.Subject != "Your Firmisto account was linked to a sign-in provider" {
		t.Errorf("email = %q", got.Subject)
	}

	page, values, _ := app.oidcReturn(t, idp, person("s-2", testutil.User1.Email))
	assertRefused(t, "second subject", "failed", page, values)
	if got := app.number(t, `SELECT count(*) FROM user_identity WHERE user_id = $1`, testutil.User1.ID); got != "1" {
		t.Errorf("%s links, want the first alone", got)
	}
	// The linked subject still signs in.
	sessionFrom(t, app.oidcSignIn(t, idp, person("s-1", testutil.User1.Email)))
}
