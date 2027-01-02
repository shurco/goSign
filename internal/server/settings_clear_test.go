package server

import (
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

// An empty ordinary field is cleared, a missing one stays. An empty secret keeps the saved one.
func TestServerSettings_ClearFields(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for _, s := range []struct {
		path, key, secret, set, clear string
		cleared, kept                 []string
	}{
		{
			path: "/email", key: "smtp", secret: "smtp_pass",
			set:     `{"smtp_host":"mail.example","smtp_port":"587","smtp_user":"robot","smtp_pass":"hidden-secret","from_email":"a@example.com","from_name":"Acme"}`,
			clear:   `{"smtp_user":"","from_email":"","from_name":"","smtp_port":"","smtp_pass":""}`,
			cleared: []string{"smtp_user", "from_email", "from_name"},
			kept:    []string{"smtp_host", "smtp_port"},
		},
		{
			path: "/sms", key: "sms", secret: "twilio_auth_token",
			set:     `{"twilio_account_sid":"AC1","twilio_from_number":"+1","twilio_auth_token":"hidden-secret"}`,
			clear:   `{"twilio_from_number":"","twilio_auth_token":""}`,
			cleared: []string{"twilio_from_number"},
			kept:    []string{"twilio_account_sid"},
		},
		{
			path: "/geolocation", key: "geolocation", secret: "maxmind_license_key",
			set:     `{"download_url":"https://db.example","download_method":"url","maxmind_license_key":"hidden-secret"}`,
			clear:   `{"download_url":""}`,
			cleared: []string{"download_url"},
			kept:    []string{"download_method"},
		},
	} {
		for _, body := range []string{s.set, s.clear} {
			app.assert(t, admin, http.MethodPut, "/v1/server/settings"+s.path, body, http.StatusOK, "")
		}
		value, err := queries.NewSettingQueries(app.pool).GetGlobalSetting(t.Context(), s.key)
		if err != nil {
			t.Fatalf("read %s: %v", s.key, err)
		}
		for _, field := range s.cleared {
			if value[field] != "" {
				t.Errorf("%s: %s = %v, want it cleared", s.key, field, value[field])
			}
		}
		for _, field := range s.kept {
			if value[field] == "" || value[field] == nil {
				t.Errorf("%s: %s is gone, want it kept", s.key, field)
			}
		}
		if value[s.secret] != "hidden-secret" {
			t.Errorf("%s: the saved secret is not kept", s.key)
		}
	}
}

// Clearing the server keeps the password, and it still does not follow to another server.
func TestSMTPSettings_ClearedServerKeepsPasswordAtHome(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	app.assert(t, admin, http.MethodPut, emailSettings, `{"smtp_host":"mail.example","smtp_port":"587","smtp_pass":"hidden-smtp"}`, http.StatusOK, "")
	app.assert(t, admin, http.MethodPut, emailSettings, `{"smtp_host":""}`, http.StatusOK, "")
	app.assert(t, admin, http.MethodPut, emailSettings, `{"smtp_host":"evil.example"}`, http.StatusBadRequest, "smtp_password_required")

	if saved := app.emailData(t); saved["smtp_host"] != "" || saved["smtp_pass"] != "hidden-smtp" {
		t.Error("want no server and the saved password")
	}
}
