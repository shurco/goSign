package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

const statusPath = "/v1/server/status"

// status returns "status code" of every check of the answer.
func (a accessApp) status(t *testing.T, sender auth) (map[string]string, string) {
	t.Helper()

	got := a.send(t, sender, http.MethodGet, statusPath, "")
	var data map[string]json.RawMessage
	if err := json.Unmarshal(got.Data, &data); got.status != http.StatusOK || err != nil {
		t.Fatalf("status: %d %s", got.status, got.body)
	}
	checks := map[string]string{}
	for name, raw := range data {
		var check struct{ Status, Code string }
		if json.Unmarshal(raw, &check) == nil { // app_url is a string
			checks[name] = strings.TrimSpace(check.Status + " " + check.Code)
		}
	}
	return checks, got.body
}

func assertChecks(t *testing.T, got map[string]string, want map[string]string) {
	t.Helper()

	for name, check := range want {
		if got[name] != check {
			t.Errorf("%s = %q, want %q", name, got[name], check)
		}
	}
}

func TestStatus_AdminOnly(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	app.assert(t, auth{}, http.MethodGet, statusPath, "", http.StatusUnauthorized, "unauthorized")
	app.assert(t, as(t, testutil.User1, ""), http.MethodGet, statusPath, "", http.StatusForbidden, "forbidden")
	app.assert(t, app.asKey(t, testutil.AdminUser.OrganizationID), http.MethodGet, statusPath, "", http.StatusForbidden, "forbidden")

	checks, _ := app.status(t, admin)
	assertChecks(t, checks, map[string]string{
		"database": "ok", "redis": "ok", "storage": "ok", "clock": "ok", "signing_key": "ok",
		"smtp":    "warning not_configured",
		"address": "ok", // testAppURL is https
	})

	app.useMail(t)
	checks, _ = app.status(t, admin)
	assertChecks(t, checks, map[string]string{"smtp": "ok"})

	// The words of the other side and the secrets stay in the log.
	app.exec(t, `UPDATE setting SET value = value || '{"smtp_port":"1"}' WHERE key = 'smtp'`)
	checks, body := app.status(t, admin)
	assertChecks(t, checks, map[string]string{"smtp": "error unreachable"})
	for _, secret := range []string{"connection refused", "127.0.0.1", "password", "postgres://"} {
		if strings.Contains(body, secret) {
			t.Errorf("the answer has %q: %s", secret, body)
		}
	}
}

func TestStatus_WorkerDown(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t) // has no worker

	checks, _ := app.status(t, as(t, testutil.AdminUser, ""))

	assertChecks(t, checks, map[string]string{"worker": "error unreachable", "database": "ok"})
}
