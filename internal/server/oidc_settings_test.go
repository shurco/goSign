package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

const oidcSettingsPath = "/v1/server/settings/oidc"

func oidcBody(issuer, extra string) string {
	body := fmt.Sprintf(`{"issuer":%q,"client_id":"firmisto","button_label":"Acme ID","default_role":"member","password_login":true`, issuer)
	return body + extra + "}"
}

func TestSettings_SecretNotReturned(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, oidcBody("https://id.acme.test", `,"client_secret":"client-s3cret","allowed_domains":["@Acme.Test "]`), http.StatusOK, "")

	for _, path := range []string{oidcSettingsPath, "/v1/server/settings"} {
		if got := app.send(t, admin, http.MethodGet, path, ""); got.status != http.StatusOK || strings.Contains(got.body, "client-s3cret") {
			t.Errorf("GET %s: %d %s", path, got.status, got.body)
		}
	}
	got := app.send(t, admin, http.MethodGet, oidcSettingsPath, "")
	for _, want := range []string{`"client_secret_set":true`, `"allowed_domains":["acme.test"]`, `"redirect_url":"` + testAppURL + `/v1/auth/oidc/callback"`} {
		if !strings.Contains(got.body, want) {
			t.Errorf("settings = %s, want %s", got.body, want)
		}
	}
	if app.number(t, `SELECT count(*) FROM setting WHERE value::text LIKE '%client-s3cret%'`) != "0" {
		t.Error("the secret is not encrypted")
	}

	// The saved secret does not go to another address.
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, oidcBody("https://evil.test", ""), http.StatusBadRequest, "oidc_secret_required")
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, oidcBody("https://id.acme.test", ""), http.StatusOK, "")
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, oidcBody("https://other.test", `,"client_secret":"new"`), http.StatusOK, "")
}

func TestSettings_OIDCRefused(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	foreign := app.organization(t, models.OrganizationRoleViewer) // of user1
	off := `,"password_login":false`
	for step, body := range map[string]string{
		"an address without https":    oidcBody("http://id.acme.test", ""),
		"no label":                    `{"issuer":"https://id.acme.test","client_id":"firmisto","default_role":"member","password_login":true}`,
		"no password_login":           `{"default_role":"member"}`,
		"an owner by default":         strings.Replace(oidcBody("https://id.acme.test", ""), "member", "owner", 1),
		"auto_create without an org":  oidcBody("https://id.acme.test", `,"auto_create":true`),
		"passwords off without a way": `{"default_role":"member","password_login":false}`,
	} {
		assertAnswer(t, step, app.send(t, admin, http.MethodPut, oidcSettingsPath, body), http.StatusBadRequest, "validation_failed")
	}
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, oidcBody("https://id.acme.test", `,"organization_id":"`+foreign+`"`), http.StatusNotFound, "not_found")
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, oidcBody("https://id.acme.test", off), http.StatusOK, "")
	app.exec(t, `UPDATE "user" SET password = NULL WHERE id = $1`, testutil.AdminUser.ID)
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, oidcBody("https://id.acme.test", off), http.StatusBadRequest, "password_not_set")
}

func TestSettings_OIDCTest(t *testing.T) {
	testutil.UseRedis(t)
	app, idp := newAccessApp(t), testutil.NewOIDCProvider(t)
	admin := as(t, testutil.AdminUser, "")
	test := func(issuer string) answer {
		return app.send(t, admin, http.MethodPost, oidcSettingsPath+"/test", fmt.Sprintf(`{"issuer":%q}`, issuer))
	}

	assertAnswer(t, "the provider", test(idp.Issuer), http.StatusOK, "")
	assertAnswer(t, "no provider there", test(idp.Issuer+"/nothing"), http.StatusBadRequest, "oidc_unreachable")
	assertAnswer(t, "without https", test("http://id.acme.test"), http.StatusBadRequest, "oidc_unreachable")
}

// Who may enter an organization is not changed by an administrator of the server who does not manage
// it, also when the organization stays the saved one.
func TestSettings_OIDCEntryOfForeignOrganization(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	org := app.organization(t, models.OrganizationRoleViewer) // of user1
	app.setOIDC(t, map[string]any{
		"issuer": "https://id.acme.test", "client_id": "firmisto", "button_label": "Acme ID", "password_login": true,
		"default_role": "member", "organization_id": org, "auto_create": true, "allowed_domains": []string{"acme.test"},
	})
	body := func(role, domain string) string {
		return strings.Replace(oidcBody("https://id.acme.test", fmt.Sprintf(`,"organization_id":%q,"auto_create":true,"allowed_domains":[%q]`, org, domain)), "member", role, 1)
	}

	app.assert(t, admin, http.MethodPut, oidcSettingsPath, body("member", "acme.test"), http.StatusOK, "") // nothing changes
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, body("member", "evil.test"), http.StatusNotFound, "not_found")
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, body("admin", "acme.test"), http.StatusNotFound, "not_found")

	app.addMember(t, org, testutil.AdminUser.ID, models.OrganizationRoleAdmin)
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, body("admin", "acme.test"), http.StatusForbidden, "forbidden")
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, body("member", "acme.test"), http.StatusOK, "")
	app.exec(t, `UPDATE organization_member SET role = 'owner' WHERE organization_id = $1 AND user_id = $2`, org, testutil.AdminUser.ID)
	app.assert(t, admin, http.MethodPut, oidcSettingsPath, body("admin", "acme.test"), http.StatusOK, "")
}
