package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

const (
	tsaPath = "/v1/server/settings/tsa"
	tsaSet  = `{"url":"http://tsa.example/api","username":"acme","password":"hidden-tsa"}`
)

func (a accessApp) assertTSA(t *testing.T, step, want string) {
	t.Helper()

	got := a.send(t, as(t, testutil.AdminUser, ""), http.MethodGet, tsaPath, "")
	if got.status != http.StatusOK || string(got.Data) != want || strings.Contains(got.body, "hidden") {
		t.Errorf("%s: %d %s, want %s", step, got.status, got.body, want)
	}
}

func TestTSA_Settings(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	const none = `{"has_password":false,"url":"","username":""}`
	app.assertTSA(t, "nothing is saved", none)

	app.assert(t, admin, http.MethodPut, tsaPath, tsaSet, http.StatusOK, "")
	app.assertTSA(t, "saved", `{"has_password":true,"url":"http://tsa.example/api","username":"acme"}`)
	if dump := databaseDump(t, app.pool); !strings.Contains(dump, "tsa.example") || strings.Contains(dump, "hidden-tsa") {
		t.Error("the database has the password as plain text, or no address")
	}
	saved, err := queries.NewSettingQueries(app.pool).GetGlobalSetting(t.Context(), "tsa")
	if err != nil || saved["tsa_password"] != "hidden-tsa" {
		t.Errorf("saved setting = %v, %v", saved, err)
	}

	before := app.settingsData(t)
	for name, body := range map[string]string{
		"metadata of a cloud":     `{"url":"http://169.254.169.254/tsa"}`,
		"file":                    `{"url":"file:///etc/passwd"}`,
		"password in the address": `{"url":"http://user:hidden@tsa.example"}`,
		"no user name":            `{"url":"http://tsa.example/api","password":"new"}`,
	} {
		got := app.send(t, admin, http.MethodPut, tsaPath, body)
		if got.status != http.StatusBadRequest || got.Code != "validation_failed" || strings.Contains(got.body, "hidden") {
			t.Errorf("%s: %d %s, want 400", name, got.status, got.body)
		}
	}
	if app.settingsData(t) != before {
		t.Error("a refused request changed the settings")
	}

	app.assert(t, admin, http.MethodPut, tsaPath, `{"url":"http://127.0.0.1:1"}`, http.StatusOK, "") // a service on the own network
	app.assertTSA(t, "without a user name", `{"has_password":false,"url":"http://127.0.0.1:1","username":""}`)

	app.assert(t, admin, http.MethodPut, tsaPath, tsaSet, http.StatusOK, "")
	app.assert(t, admin, http.MethodPut, tsaPath, `{"url":"","username":"acme"}`, http.StatusOK, "")
	app.assertTSA(t, "removed", none)
}

// The saved password never goes to an address or with a user name that it was not entered for.
func TestTSA_PasswordNeedsSameAddress(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	app.assert(t, admin, http.MethodPut, tsaPath, `{"url":"http://tsa.example","username":"acme"}`, http.StatusOK, "") // nothing is saved yet
	app.assert(t, admin, http.MethodPut, tsaPath, tsaSet, http.StatusOK, "")

	before := app.settingsData(t)
	for _, body := range []string{
		`{"url":"http://other.example/api","username":"acme"}`,
		`{"url":"https://tsa.example/api","username":"acme"}`,
		`{"url":"http://tsa.example/api","username":"other"}`,
	} {
		app.assert(t, admin, http.MethodPut, tsaPath, body, http.StatusBadRequest, "tsa_password_required")
	}
	if app.settingsData(t) != before {
		t.Error("a refused request changed the settings")
	}

	app.assert(t, admin, http.MethodPut, tsaPath, `{"url":" http://tsa.example/api ","username":"acme"}`, http.StatusOK, "")
	app.assertTSA(t, "same address", `{"has_password":true,"url":"http://tsa.example/api","username":"acme"}`)
	app.assert(t, admin, http.MethodPut, tsaPath, `{"url":"http://other.example","username":"other","password":"hidden-new"}`, http.StatusOK, "")
	app.assertTSA(t, "new password", `{"has_password":true,"url":"http://other.example","username":"other"}`)
}
