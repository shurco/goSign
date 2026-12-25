package server

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

type settingsRequest struct{ method, path, body string }

// settingsData is everything the server stores about settings, to see that nothing changed.
func (a accessApp) settingsData(t *testing.T) string {
	t.Helper()

	var data string
	err := a.pool.QueryRow(t.Context(), `
		SELECT concat_ws(E'\n',
			(SELECT string_agg(s::text, E'\n' ORDER BY key) FROM setting s),
			(SELECT string_agg(w::text, E'\n' ORDER BY id) FROM webhook w),
			(SELECT string_agg(e::text, E'\n' ORDER BY id) FROM email_template e),
			(SELECT string_agg(b::text, E'\n' ORDER BY organization_id) FROM brand b))
	`).Scan(&data)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	return data
}

func (a accessApp) assertNotFound(t *testing.T, name string, sender auth, requests []settingsRequest) {
	t.Helper()

	for _, r := range requests {
		if got := a.send(t, sender, r.method, r.path, r.body); got.status != http.StatusNotFound || got.Code != "not_found" {
			t.Errorf("%s: %s %s: %d %s, want 404", name, r.method, r.path, got.status, got.body)
		}
	}
}

func TestServerSettings_AdminOnly(t *testing.T) {
	const prefix, oldPrefix = "/v1/server/settings", "/v1/settings"
	app := newAccessApp(t)
	routes := []settingsRequest{
		{http.MethodGet, "/", ""},
		{http.MethodPut, "/email", `{"smtp_host":"changed.example"}`},
		{http.MethodPut, "/sms", `{}`},
		{http.MethodPut, "/storage", `{}`},
		{http.MethodPut, "/geolocation", `{"download_method":"url"}`},
		{http.MethodDelete, "/geolocation/maxmind-key", ""},
		{http.MethodPost, "/email/test", `{}`},
		{http.MethodPost, "/sms/test", `{}`},
		{http.MethodPost, "/storage/test", `{}`},
		{http.MethodPost, "/geolocation/download", `{}`},
	}

	registered, listed := map[string]bool{}, map[string]bool{}
	for _, r := range app.GetRoutes(true) {
		if strings.HasPrefix(r.Path, prefix) && r.Method != http.MethodHead {
			registered[r.Method+" "+r.Path] = true
		}
	}
	for _, r := range routes {
		listed[r.method+" "+prefix+r.path] = true
	}
	if !maps.Equal(registered, listed) {
		t.Errorf("registered = %v, listed = %v", slices.Sorted(maps.Keys(registered)), slices.Sorted(maps.Keys(listed)))
	}

	admin := as(t, testutil.AdminUser, "")
	before := app.settingsData(t)
	for _, r := range routes {
		app.assert(t, auth{}, r.method, prefix+r.path, r.body, http.StatusUnauthorized, "unauthorized")
		app.assert(t, as(t, testutil.User1, ""), r.method, prefix+r.path, r.body, http.StatusForbidden, "forbidden")
		// The key of an administrator's organization is not the administrator.
		app.assert(t, app.asKey(t, testutil.AdminUser.AccountID), r.method, prefix+r.path, r.body, http.StatusForbidden, "forbidden")
		app.assert(t, admin, r.method, oldPrefix+r.path, r.body, http.StatusNotFound, "not_found")
	}
	if app.settingsData(t) != before {
		t.Error("a refused request changed the settings")
	}

	for _, r := range routes {
		switch got := app.send(t, admin, r.method, prefix+r.path, r.body); got.status {
		case http.StatusOK, http.StatusBadRequest, http.StatusServiceUnavailable: // no SMS provider, no worker
		default:
			t.Errorf("admin: %s %s: %d %s", r.method, r.path, got.status, got.body)
		}
	}
	if !strings.Contains(app.settingsData(t), "changed.example") {
		t.Error("the administrator could not change the settings")
	}
}

// The answer has neither secrets nor data of the organization the administrator works in.
func TestServerSettings_Get(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for _, r := range []settingsRequest{
		{http.MethodPut, "/v1/server/settings/email", `{"smtp_host":"mail.example","smtp_pass":"hidden-smtp"}`},
		{http.MethodPut, "/v1/server/settings/sms", `{"twilio_auth_token":"hidden-sms"}`},
		{http.MethodPut, "/v1/server/settings/storage", `{"provider":"s3","access_key_id":"hidden-id","secret_access_key":"hidden-storage"}`},
		{http.MethodPut, "/v1/server/settings/geolocation", `{"maxmind_license_key":"hidden-license"}`},
		{http.MethodPut, "/v1/settings/branding", `{"branding":{"company_name":"Acme"}}`},
	} {
		if got := app.send(t, admin, r.method, r.path, r.body); got.status != http.StatusOK || strings.Contains(got.body, "hidden") {
			t.Fatalf("PUT %s: %d %s", r.path, got.status, got.body)
		}
	}

	got := app.send(t, admin, http.MethodGet, "/v1/server/settings", "")
	var settings map[string]any
	if err := json.Unmarshal(got.Data, &settings); err != nil || got.status != http.StatusOK {
		t.Fatalf("get settings: %d %s", got.status, got.body)
	}
	if keys := slices.Sorted(maps.Keys(settings)); !slices.Equal(keys, []string{"email", "geolocation", "sms", "storage"}) {
		t.Errorf("settings = %v, want only those of the server", keys)
	}
	if !strings.Contains(got.body, "mail.example") || strings.Contains(got.body, "hidden-") {
		t.Errorf("settings: %s, want the host and no secrets", got.body)
	}
}

// secretSettings are the settings with a secret, and a change without it that a page can send.
var secretSettings = []struct{ path, key, secret, set, change string }{
	{"/email", "smtp", "smtp_pass", `{"smtp_pass":"hidden-secret"}`, `{"smtp_host":"new","smtp_pass":""}`},
	{"/sms", "sms", "twilio_auth_token", `{"twilio_auth_token":"hidden-secret"}`, `{"twilio_account_sid":"new","twilio_auth_token":""}`},
	{"/storage", "storage", "secret_access_key", `{"provider":"s3","secret_access_key":"hidden-secret"}`, `{"provider":"new"}`},
	{"/geolocation", "geolocation", "maxmind_license_key", `{"maxmind_license_key":"hidden-secret"}`, `{"download_url":"new"}`},
}

func TestServerSettings_KeepSecrets(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for _, s := range secretSettings {
		for _, body := range []string{s.set, s.change} {
			app.assert(t, admin, http.MethodPut, "/v1/server/settings"+s.path, body, http.StatusOK, "")
		}
		var secret, value string
		if err := app.pool.QueryRow(t.Context(), `SELECT value->>$2, value FROM setting WHERE key = $1`, s.key, s.secret).Scan(&secret, &value); err != nil {
			t.Fatalf("read %s: %v", s.key, err)
		}
		if secret != "hidden-secret" || !strings.Contains(value, `"new"`) {
			t.Errorf("%s = %s, want the change and the old secret", s.key, value)
		}
	}
}

// A setting that the server cannot read is neither shown as an empty one nor replaced.
func TestServerSettings_UnreadableSetting(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	app.exec(t, `UPDATE setting SET value = '"unreadable"'`)

	before := app.settingsData(t)
	app.assert(t, admin, http.MethodGet, "/v1/server/settings", "", http.StatusInternalServerError, "internal")
	for _, s := range secretSettings {
		app.assert(t, admin, http.MethodPut, "/v1/server/settings"+s.path, s.change, http.StatusInternalServerError, "internal")
	}
	if app.settingsData(t) != before {
		t.Error("a failed request changed the settings")
	}

	app.exec(t, `DELETE FROM setting`)
	if got := app.send(t, admin, http.MethodGet, "/v1/server/settings", ""); got.status != http.StatusOK || !strings.Contains(got.body, `"smtp_host":""`) {
		t.Errorf("nothing is stored: %d %s, want the defaults", got.status, got.body)
	}
}

// The end of the license key tells one key from another. A short key would be shown almost whole.
func TestServerSettings_MaskedLicenseKey(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for key, want := range map[string]string{"abcdefghi": "…fghi", "abcdefgh": "…", "abc": "…"} {
		app.assert(t, admin, http.MethodPut, "/v1/server/settings/geolocation", `{"maxmind_license_key":"`+key+`"}`, http.StatusOK, "")
		got := app.send(t, admin, http.MethodGet, "/v1/server/settings", "")
		var settings struct {
			Geolocation struct {
				Set    bool   `json:"maxmind_license_key_set"`
				Masked string `json:"maxmind_license_key_masked"`
			} `json:"geolocation"`
		}
		if err := json.Unmarshal(got.Data, &settings); err != nil || !settings.Geolocation.Set || settings.Geolocation.Masked != want {
			t.Errorf("key %s: %+v, %v, want %s", key, settings.Geolocation, err, want)
		}
	}
}

func (a accessApp) newWebhook(t *testing.T, sender auth) string {
	t.Helper()

	got := a.send(t, sender, http.MethodPost, "/v1/settings/webhooks", `{"url":"https://hook.example","events":["*"],"secret":"hidden"}`)
	var created models.Webhook
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
		t.Fatalf("create webhook: %d %s", got.status, got.body)
	}
	return created.ID
}

func TestWebhookIsolation(t *testing.T) {
	app := newAccessApp(t)
	foreign := app.newWebhook(t, as(t, testutil.AdminUser, ""))

	before := app.settingsData(t)
	for name, sender := range map[string]auth{"user": as(t, testutil.User1, ""), "key": app.asKey(t, testutil.User1.AccountID)} {
		for _, id := range []string{foreign, uuid.NewString(), "abc"} {
			path := "/v1/settings/webhooks/" + id
			app.assertNotFound(t, name, sender, []settingsRequest{
				{http.MethodGet, path, ""},
				{http.MethodPut, path, `{"url":"https://stolen.example","events":["*"],"account_id":"` + testutil.AdminUser.AccountID + `"}`},
				{http.MethodDelete, path, ""},
			})
		}
		if got := app.send(t, sender, http.MethodGet, "/v1/settings/webhooks", ""); got.status != http.StatusOK || strings.Contains(got.body, foreign) {
			t.Errorf("%s: list: %d %s, want no foreign webhooks", name, got.status, got.body)
		}
	}
	if app.settingsData(t) != before {
		t.Error("a request to a foreign webhook changed the data")
	}
}

// Webhooks follow the organization of the token, not the personal one of the user.
func TestWebhooks_SwitchedOrganization(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	member, home := as(t, testutil.User2, org), as(t, testutil.User2, "")
	path := "/v1/settings/webhooks/" + app.newWebhook(t, member)

	app.assert(t, app.asKey(t, org), http.MethodGet, path, "", http.StatusOK, "")
	app.assert(t, home, http.MethodGet, path, "", http.StatusNotFound, "not_found")
	app.assert(t, member, http.MethodPut, path, `{"url":"https://new.example","events":["*"]}`, http.StatusOK, "")
	app.assert(t, member, http.MethodDelete, path, "", http.StatusNoContent, "")
	app.assert(t, member, http.MethodGet, path, "", http.StatusNotFound, "not_found")
}

func TestWebhooks_SecretIsWriteOnly(t *testing.T) {
	app := newAccessApp(t)
	owner := as(t, testutil.User1, "")
	id := app.newWebhook(t, owner)
	path := "/v1/settings/webhooks/" + id

	for _, step := range []struct{ body, want string }{
		{`{"url":"https://a.example","events":["*"]}`, "hidden"}, // the client cannot send back what it does not see
		{`{"url":"https://a.example","events":["*"],"secret":"hidden-2"}`, "hidden-2"},
		{`{"url":"https://a.example","events":["*"],"secret":""}`, "hidden-2"}, // a form sends an empty field
	} {
		for _, r := range []settingsRequest{{http.MethodPut, path, step.body}, {http.MethodGet, path, ""}, {http.MethodGet, "/v1/settings/webhooks", ""}} {
			if got := app.send(t, owner, r.method, r.path, r.body); got.status != http.StatusOK || strings.Contains(got.body, "hidden") {
				t.Errorf("%s %s: %d %s, want no secret", r.method, r.path, got.status, got.body)
			}
		}
		var secret string
		if err := app.pool.QueryRow(t.Context(), `SELECT secret FROM webhook WHERE id = $1`, id).Scan(&secret); err != nil || secret != step.want {
			t.Errorf("after PUT %s: secret = %q, %v, want %q", step.body, secret, err, step.want)
		}
	}
}

func TestAPIKeys_PerOrg(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	member, home := as(t, testutil.User2, org), as(t, testutil.User2, "")

	got := app.send(t, member, http.MethodPost, "/v1/settings/api", `{"name":"ci"}`)
	var created struct {
		Key    string        `json:"key"`
		APIKey models.APIKey `json:"api_key"`
	}
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
		t.Fatalf("create key: %d %s", got.status, got.body)
	}
	if created.APIKey.AccountID != org {
		t.Errorf("organization of the key = %q, want %s", created.APIKey.AccountID, org)
	}

	for name, sender := range map[string]auth{"member": member, "home": home} {
		got := app.send(t, sender, http.MethodGet, "/v1/settings/api", "")
		if shown := strings.Contains(got.body, created.APIKey.ID); got.status != http.StatusOK || shown != (name == "member") || strings.Contains(got.body, created.Key) {
			t.Errorf("%s: list: %d %s", name, got.status, got.body)
		}
	}
	path := "/v1/settings/api/" + created.APIKey.ID
	app.assertNotFound(t, "home", home, []settingsRequest{{http.MethodPatch, path, `{"enabled":false}`}, {http.MethodDelete, path, ""}})
	app.assert(t, auth{"X-API-Key", created.Key}, http.MethodGet, "/v1/templates", "", http.StatusOK, "")

	app.assert(t, member, http.MethodPost, "/v1/settings/api", `{"name":1}`, http.StatusBadRequest, "validation_failed")
	app.assert(t, member, http.MethodDelete, path, "", http.StatusOK, "")
	app.assert(t, auth{"X-API-Key", created.Key}, http.MethodGet, "/v1/templates", "", http.StatusUnauthorized, "unauthorized")
}

func TestBrand_PerOrg(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	member, home := as(t, testutil.User2, org), as(t, testutil.User2, "")
	const path = "/v1/settings/branding"

	app.assert(t, member, http.MethodPut, path, `{"branding":{"company_name":"Shared"}}`, http.StatusOK, "")
	app.assert(t, home, http.MethodPut, path, `{"branding":{"company_name":"Personal"}}`, http.StatusOK, "")
	// The body does not choose the organization.
	app.assert(t, home, http.MethodPut, path, `{"organization_id":"`+org+`","branding":{"organization_id":"`+org+`","logo_url":"stolen"}}`, http.StatusOK, "")

	for name, c := range map[string]struct {
		sender auth
		want   string
	}{
		"member": {member, "Shared"}, "owner": {as(t, testutil.User1, org), "Shared"}, "key": {app.asKey(t, org), "Shared"},
		"home": {home, "Personal"}, "stranger": {as(t, testutil.AdminUser, ""), ""},
	} {
		got := app.send(t, c.sender, http.MethodGet, path, "")
		var data struct {
			Branding models.BrandingSettings `json:"branding"`
		}
		if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusOK || data.Branding.CompanyName != c.want {
			t.Errorf("%s: %d %s, want %q", name, got.status, got.body, c.want)
		}
		if strings.Contains(got.body, "stolen") != (name == "home") {
			t.Errorf("%s: %s", name, got.body)
		}
	}
}

func TestOrganizationLocale_PerOrg(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	app.assert(t, as(t, testutil.User2, org), http.MethodPut, "/v1/settings/i18n/account/locale", `{"locale":"de"}`, http.StatusOK, "")

	var changed []string
	if err := app.pool.QueryRow(t.Context(), `SELECT array_agg(id::text) FROM organization WHERE locale = 'de'`).Scan(&changed); err != nil {
		t.Fatalf("read locales: %v", err)
	}
	if !slices.Equal(changed, []string{org}) {
		t.Errorf("organizations with the new language = %v, want %s", changed, org)
	}
}

func TestEmailTemplate_ForeignOrg(t *testing.T) {
	app := newAccessApp(t)
	got := app.send(t, as(t, testutil.AdminUser, ""), http.MethodPost, "/v1/settings/email/templates", `{"name":"private","subject":"original","content":"original"}`)
	var created struct {
		Template models.EmailTemplate `json:"template"`
	}
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
		t.Fatalf("create template: %d %s", got.status, got.body)
	}
	var system string
	if err := app.pool.QueryRow(t.Context(), `SELECT id FROM email_template WHERE organization_id IS NULL AND name = 'invitation' AND locale = 'en'`).Scan(&system); err != nil {
		t.Fatalf("get system template: %v", err)
	}
	const path, body = "/v1/settings/email/templates", `{"subject":"stolen","content":"stolen"}`

	before := app.settingsData(t)
	for name, sender := range map[string]auth{"user": as(t, testutil.User1, ""), "key": app.asKey(t, testutil.User1.AccountID)} {
		for _, id := range []string{created.Template.ID, uuid.NewString(), "abc"} {
			app.assertNotFound(t, name, sender, []settingsRequest{{http.MethodPut, path + "/" + id, body}, {http.MethodDelete, path + "/" + id, ""}})
		}
		app.assertNotFound(t, name, sender, []settingsRequest{{http.MethodGet, path + "/private", ""}})

		// Everybody reads the templates of the server, but an organization does not change them.
		list := app.send(t, sender, http.MethodGet, path, "")
		if list.status != http.StatusOK || !strings.Contains(list.body, system) || strings.Contains(list.body, created.Template.ID) {
			t.Errorf("%s: list: %d %s, want only the system templates", name, list.status, list.body)
		}
		app.assert(t, sender, http.MethodPut, path+"/"+system, body, http.StatusForbidden, "forbidden")
		app.assert(t, sender, http.MethodDelete, path+"/"+system, "", http.StatusForbidden, "forbidden")
	}
	if app.settingsData(t) != before {
		t.Error("a refused request changed a template")
	}

	owner := as(t, testutil.AdminUser, "")
	app.assert(t, owner, http.MethodPut, path+"/"+created.Template.ID, `{"subject":"new","content":"new"}`, http.StatusOK, "")
	app.assert(t, owner, http.MethodDelete, path+"/"+created.Template.ID, "", http.StatusOK, "")
}
