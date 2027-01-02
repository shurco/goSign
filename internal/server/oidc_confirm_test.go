package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

// confirm goes through the provider as a signed in person and returns the confirmation.
func (a accessApp) confirm(t *testing.T, idp *testutil.OIDCProvider, claims map[string]any) string {
	t.Helper()

	w := a.oidcStart(t, "?confirm=1")
	if !strings.Contains(w.address, "prompt=login") || !strings.Contains(w.address, "max_age=0") {
		t.Errorf("address = %s, want the provider to ask again", w.address)
	}
	code, state := idp.Authorize(t, w.address, claims)
	page, values := a.oidcBack(t, code, state, w.cookie)
	if page != "/settings/security" || values.Get("oidc") == "" {
		t.Fatalf("confirmation: %s#%v", page, values)
	}
	assertAnswer(t, "confirmation as a sign-in", a.oidcExchange(t, values.Get("oidc"), w.cookie), http.StatusBadRequest, "sign_in_expired")
	return values.Get("oidc")
}

// Who has no password turns 2FA on and off, and makes new codes, by confirming through the provider.
func TestOIDC_ConfirmTwoFactor(t *testing.T) {
	app, idp := oidcApp(t, map[string]any{"auto_create": true, "allowed_domains": []string{"acme.test"}})
	ann := person("s-1", "ann@acme.test")
	s := sessionFrom(t, app.oidcSignIn(t, idp, ann))
	call := func(path, body string) answer {
		return app.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/"+path, body)
	}

	assertAnswer(t, "setup with a password", call("setup", `{"password":"x"}`), http.StatusBadRequest, "password_not_set")
	assertAnswer(t, "unknown confirmation", call("setup", `{"confirmation":"nothing"}`), http.StatusBadRequest, "oidc_confirm_expired")

	confirmation := app.confirm(t, idp, ann)
	got := call("setup", fmt.Sprintf(`{"confirmation":%q}`, confirmation))
	secret := setupSecret(t, got)
	enable := fmt.Sprintf(`{"confirmation":%q,"code":%q}`, confirmation, totpCode(t, secret))
	codes := recoveryCodes(t, call("enable", enable))
	assertAnswer(t, "used confirmation", call("disable", fmt.Sprintf(`{"confirmation":%q,"code":%q}`, confirmation, codes[0])), http.StatusBadRequest, "oidc_confirm_expired")

	confirmation = app.confirm(t, idp, ann)
	assertAnswer(t, "wrong code", call("recovery-codes", fmt.Sprintf(`{"confirmation":%q,"code":"abcdefghij"}`, confirmation)), http.StatusBadRequest, "invalid_2fa_code")
	codes = recoveryCodes(t, call("recovery-codes", fmt.Sprintf(`{"confirmation":%q,"code":%q}`, confirmation, codes[0])))

	confirmation = app.confirm(t, idp, ann)
	assertAnswer(t, "disable", call("disable", fmt.Sprintf(`{"confirmation":%q,"code":%q}`, confirmation, codes[0])), http.StatusOK, "")
}

// The code of a sign-in does not stand in for a password: it was not asked for the change.
func TestOIDC_SignInCodeIsNoConfirmation(t *testing.T) {
	app, idp := oidcApp(t, map[string]any{"auto_create": true, "allowed_domains": []string{"acme.test"}})
	ann := person("s-1", "ann@acme.test")
	s := sessionFrom(t, app.oidcSignIn(t, idp, ann))

	_, values, _ := app.oidcReturn(t, idp, ann)
	assertAnswer(t, "sign-in code", app.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/setup", fmt.Sprintf(`{"confirmation":%q}`, values.Get("code"))),
		http.StatusBadRequest, "oidc_confirm_expired")
}

// A provider that does not say when the person signed in may have asked nobody: no confirmation.
func TestOIDC_ConfirmNeedsAuthTime(t *testing.T) {
	app, idp := oidcApp(t, map[string]any{"auto_create": true, "allowed_domains": []string{"acme.test"}})
	ann := person("s-1", "ann@acme.test")
	sessionFrom(t, app.oidcSignIn(t, idp, ann))

	w := app.oidcStart(t, "?confirm=1")
	code, state := idp.Authorize(t, w.address, map[string]any{"sub": "s-1", "auth_time": nil})
	page, values := app.oidcBack(t, code, state, w.cookie)
	if page != "/settings/security" || values.Get("error") != "no_auth_time" || values.Get("oidc") != "" {
		t.Errorf("%s#%v, want the refusal no_auth_time", page, values)
	}
}

// A confirmation is of one person, and it links nobody.
func TestOIDC_ConfirmOfAnotherPerson(t *testing.T) {
	app, idp := oidcApp(t, map[string]any{"auto_create": true, "allowed_domains": []string{"acme.test"}})
	s := sessionFrom(t, app.oidcSignIn(t, idp, person("s-1", "ann@acme.test")))
	sessionFrom(t, app.oidcSignIn(t, idp, person("s-2", "bob@acme.test")))

	theirs := app.confirm(t, idp, person("s-2", "bob@acme.test"))
	assertAnswer(t, "of another person", app.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/setup", fmt.Sprintf(`{"confirmation":%q}`, theirs)),
		http.StatusBadRequest, "oidc_confirm_expired")

	for step, claims := range map[string]map[string]any{
		"not linked":           person("s-3", testutil.User1.Email),
		"an old sign-in there": {"sub": "s-1", "auth_time": time.Now().Add(-time.Hour).Unix()},
	} {
		w := app.oidcStart(t, "?confirm=1")
		code, state := idp.Authorize(t, w.address, claims)
		if page, values := app.oidcBack(t, code, state, w.cookie); page != "/settings/security" || values.Get("error") != "failed" {
			t.Errorf("%s: %s#%v, want the refusal", step, page, values)
		}
	}
	if app.number(t, `SELECT count(*) FROM user_identity WHERE user_id = $1`, testutil.User1.ID) != "0" {
		t.Error("the confirmation has linked an account")
	}
}
