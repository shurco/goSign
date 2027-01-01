package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/oidc"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

const oidcLabel = "Acme ID"

// oidcApp is an app with the stub provider set up; change overrides the settings.
func oidcApp(t *testing.T, change map[string]any) (accessApp, *testutil.OIDCProvider) {
	t.Helper()

	testutil.UseRedis(t)
	app, idp := newAccessApp(t), testutil.NewOIDCProvider(t)
	settings := map[string]any{
		"issuer": idp.Issuer, "client_id": testutil.OIDCClientID, "client_secret": testutil.OIDCClientSecret,
		"button_label": oidcLabel, "password_login": true, "default_role": "member",
	}
	maps.Copy(settings, change)
	app.setOIDC(t, settings)
	return app, idp
}

func (a accessApp) setOIDC(t *testing.T, settings map[string]any) {
	t.Helper()

	if _, err := queries.NewSettingQueries(a.pool).PatchGlobalSetting(t.Context(), oidc.SettingKey, settings, oidc.SettingKey); err != nil {
		t.Fatalf("save the settings: %v", err)
	}
}

// person are the claims of somebody whose address the provider has confirmed.
func person(subject, email string) map[string]any {
	return map[string]any{"sub": subject, "email": email, "email_verified": true, "given_name": "Ann", "family_name": "Lee"}
}

// way is a way through the provider that a browser has started.
type way struct {
	address string // of the provider
	cookie  string // the Cookie header of the browser
}

func oidcBrowser(t *testing.T, got answer) string {
	t.Helper()

	for _, cookie := range (&http.Response{Header: got.header}).Cookies() {
		if cookie.Name == "firmisto_oidc" && cookie.Value != "" {
			if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
				t.Errorf("cookie = %s, want HttpOnly and SameSite=Lax", cookie.String())
			}
			return cookie.Name + "=" + cookie.Value
		}
	}
	t.Fatalf("no cookie of the browser in %d %s", got.status, got.body)
	return ""
}

func (a accessApp) oidcStart(t *testing.T, query string) way {
	t.Helper()

	got := a.send(t, auth{}, http.MethodGet, "/v1/auth/oidc/login"+query, "")
	if got.status != http.StatusSeeOther {
		t.Fatalf("login: %d %s", got.status, got.body)
	}
	return way{address: got.header.Get("Location"), cookie: oidcBrowser(t, got)}
}

// oidcBack is the way back from the provider in a browser with the cookie. It returns the page of
// the web app and the values of its fragment.
func (a accessApp) oidcBack(t *testing.T, code, state, cookie string) (page string, values url.Values) {
	t.Helper()

	got := a.send(t, auth{}, http.MethodGet, "/v1/auth/oidc/callback?"+url.Values{"code": {code}, "state": {state}}.Encode(), "", "Cookie", cookie)
	address, fragment, found := strings.Cut(got.header.Get("Location"), "#")
	if got.status != http.StatusSeeOther || !found {
		t.Fatalf("callback: %d %s %q", got.status, got.body, got.header.Get("Location"))
	}
	if refreshCookie(got.header) != nil {
		t.Errorf("the callback has opened a session")
	}
	values, err := url.ParseQuery(fragment)
	if err != nil {
		t.Fatalf("fragment %q: %v", fragment, err)
	}
	page, ok := strings.CutPrefix(address, testAppURL)
	if !ok {
		t.Fatalf("the way back goes to %s", address)
	}
	return page, values
}

func (a accessApp) oidcExchange(t *testing.T, code, cookie string) answer {
	t.Helper()
	return a.send(t, auth{}, http.MethodPost, "/v1/auth/oidc/exchange", fmt.Sprintf(`{"code":%q}`, code), "Cookie", cookie)
}

// oidcReturn goes the whole way through the provider and returns what the web app gets.
func (a accessApp) oidcReturn(t *testing.T, idp *testutil.OIDCProvider, claims map[string]any) (page string, values url.Values, cookie string) {
	t.Helper()

	w := a.oidcStart(t, "")
	code, state := idp.Authorize(t, w.address, claims)
	page, values = a.oidcBack(t, code, state, w.cookie)
	return page, values, w.cookie
}

func (a accessApp) oidcSignIn(t *testing.T, idp *testutil.OIDCProvider, claims map[string]any) answer {
	t.Helper()

	_, values, cookie := a.oidcReturn(t, idp, claims)
	if values.Get("code") == "" {
		t.Fatalf("no code of the way back: %v", values)
	}
	return a.oidcExchange(t, values.Get("code"), cookie)
}

// assertRefused checks that the way back ends with the error and signs nobody in.
func assertRefused(t *testing.T, step, want string, page string, values url.Values) {
	t.Helper()

	if page != "/auth/callback" || values.Get("error") != want || values.Get("request") == "" || values.Get("code") != "" {
		t.Errorf("%s: %s#%v, want the error %s", step, page, values, want)
	}
}

// profile is what GET /v1/users/me says about the person.
func (a accessApp) profile(t *testing.T, s session) (p struct {
	User struct {
		ID          string `json:"id"`
		Email       string `json:"email"`
		HasPassword bool   `json:"has_password"`
		OIDC        *struct {
			Label string `json:"label"`
			Email string `json:"email"`
		} `json:"oidc"`
	} `json:"user"`
}) {
	t.Helper()

	got := a.send(t, s.auth(), http.MethodGet, "/v1/users/me", "")
	if err := json.Unmarshal(got.Data, &p); got.status != http.StatusOK || err != nil {
		t.Fatalf("profile: %d %s", got.status, got.body)
	}
	return p
}

// number is the one value of the query, as text.
func (a accessApp) number(t *testing.T, sql string, args ...any) string {
	t.Helper()

	var n int
	if err := a.pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return fmt.Sprint(n)
}
