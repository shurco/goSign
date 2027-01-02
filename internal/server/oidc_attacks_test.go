package server

import (
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

func TestOIDC_WrongNonce(t *testing.T) {
	app, idp := oidcApp(t, nil)
	claims := person("s-1", testutil.User1.Email)
	claims["nonce"] = "another"

	page, values, _ := app.oidcReturn(t, idp, claims)
	assertRefused(t, "wrong nonce", "failed", page, values)
}

func TestOIDC_WrongAudience(t *testing.T) {
	app, idp := oidcApp(t, nil)
	for step, change := range map[string]map[string]any{
		"another client":                 {"aud": "another"},
		"several clients, none named":    {"aud": []string{testutil.OIDCClientID, "another"}},
		"several clients, another named": {"aud": []string{testutil.OIDCClientID, "another"}, "azp": "another"},
		"expired":                        {"exp": 1},
		"another issuer":                 {"iss": "https://evil.test"},
	} {
		claims := person("s-1", testutil.User1.Email)
		for name, value := range change {
			claims[name] = value
		}
		page, values, _ := app.oidcReturn(t, idp, claims)
		assertRefused(t, step, "failed", page, values)
	}
	if app.number(t, `SELECT count(*) FROM user_identity`) != "0" {
		t.Error("an account is linked")
	}
}

// The state and the code of the way back work once.
func TestOIDC_StateReused(t *testing.T) {
	app, idp := oidcApp(t, nil)
	w := app.oidcStart(t, "")
	code, state := idp.Authorize(t, w.address, person("s-1", testutil.User1.Email))
	_, values := app.oidcBack(t, code, state, w.cookie)

	again, _ := idp.Authorize(t, w.address, person("s-1", testutil.User1.Email))
	page, refused := app.oidcBack(t, again, state, w.cookie)
	assertRefused(t, "used state", "failed", page, refused)
	page, refused = app.oidcBack(t, again, "unknown", w.cookie)
	assertRefused(t, "unknown state", "failed", page, refused)

	sessionFrom(t, app.oidcExchange(t, values.Get("code"), w.cookie))
	assertAnswer(t, "used code", app.oidcExchange(t, values.Get("code"), w.cookie), http.StatusBadRequest, "sign_in_expired")
	assertAnswer(t, "unknown code", app.oidcExchange(t, "nothing", w.cookie), http.StatusBadRequest, "sign_in_expired")
}

// A way through the provider that one browser has started does not sign another one in, neither at
// the way back nor with the code of it. The other browser does not use them up.
func TestOIDC_OtherBrowser(t *testing.T) {
	app, idp := oidcApp(t, nil)
	mine, other := app.oidcStart(t, ""), app.oidcStart(t, "")
	code, state := idp.Authorize(t, mine.address, person("s-1", testutil.User1.Email))

	for step, cookie := range map[string]string{"another browser": other.cookie, "a browser without a cookie": ""} {
		page, values := app.oidcBack(t, code, state, cookie)
		assertRefused(t, step, "failed", page, values)
	}
	_, values := app.oidcBack(t, code, state, mine.cookie)
	assertAnswer(t, "code in another browser", app.oidcExchange(t, values.Get("code"), other.cookie), http.StatusBadRequest, "sign_in_expired")
	assertAnswer(t, "code without a cookie", app.oidcExchange(t, values.Get("code"), ""), http.StatusBadRequest, "sign_in_expired")
	assertAnswer(t, "page of another site", app.send(t, auth{}, http.MethodPost, "/v1/auth/oidc/exchange", `{"code":"`+values.Get("code")+`"}`,
		"Cookie", mine.cookie, "Origin", "https://evil.test"), http.StatusForbidden, "forbidden")
	sessionFrom(t, app.oidcExchange(t, values.Get("code"), mine.cookie))
}

// A change of the password between the way back and the exchange ends the code.
func TestOIDC_CodeEndsWithPassword(t *testing.T) {
	app, idp := oidcApp(t, nil)
	_, values, cookie := app.oidcReturn(t, idp, person("s-1", testutil.User1.Email))
	app.exec(t, `UPDATE "user" SET password = 'another' WHERE id = $1`, testutil.User1.ID)

	assertAnswer(t, "password changed meanwhile", app.oidcExchange(t, values.Get("code"), cookie), http.StatusBadRequest, "sign_in_expired")
}
