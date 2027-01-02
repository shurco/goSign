package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
)

func (a accessApp) me(t *testing.T, sender auth, method, body string) map[string]any {
	t.Helper()

	got := a.send(t, sender, method, "/v1/users/me", body)
	var data map[string]any
	if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusOK {
		t.Fatalf("%s /v1/users/me: %d %s", method, got.status, got.body)
	}
	return data
}

func TestMe_Shape(t *testing.T) {
	app := newAccessApp(t)
	acme := app.organization(t, models.OrganizationRoleViewer)
	app.exec(t, `UPDATE "user" SET first_name = 'Ann', last_name = NULL, preferred_locale = 'de' WHERE id = $1`, testutil.User2.ID)
	user := map[string]any{
		"id": testutil.User2.ID, "first_name": "Ann", "last_name": "", "email": testutil.User2.Email, "locale": "de",
		"has_password": true, "two_factor": false, "recovery_codes_left": float64(0),
	}

	want := map[string]any{
		"user": user, "server_admin": false, "mail_ready": false,
		"permissions":  []any{"document.read", "member.read", "org.read", "profile.manage", "template.read"},
		"organization": map[string]any{"id": acme, "name": "Acme", "role": "viewer", "personal": false, "timezone": "UTC"},
	}
	if got := app.me(t, as(t, testutil.User2, acme), http.MethodGet, ""); !reflect.DeepEqual(got, want) {
		t.Errorf("in the organization: %v, want %v", got, want)
	}

	home := app.me(t, as(t, testutil.User2, ""), http.MethodGet, "")["organization"].(map[string]any)
	if home["id"] != testutil.User2.OrganizationID || home["role"] != "owner" || home["personal"] != true {
		t.Errorf("at home: %v", home)
	}
	if admin := app.me(t, as(t, testutil.AdminUser, ""), http.MethodGet, ""); admin["server_admin"] != true {
		t.Errorf("server administrator: %v", admin)
	}
}

// The send page offers only links while this is false.
func TestMe_MailReady(t *testing.T) {
	app := newAccessApp(t)
	mailbox.Use(t, app.pool, nil)

	if got := app.me(t, as(t, testutil.User2, ""), http.MethodGet, ""); got["mail_ready"] != true {
		t.Errorf("mail_ready = %v with a mail server, want true", got["mail_ready"])
	}
}

func TestUpdateMe(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer) // the profile is not a matter of the role
	sender := as(t, testutil.User2, org)

	for _, step := range []struct{ body, first, last, locale string }{
		{`{"first_name":" Ann ","last_name":"Lee"}`, "Ann", "Lee", ""},
		{`{"locale":"ru"}`, "Ann", "Lee", "ru"},
		{`{"first_name":"Bob","email":"x@example.com","role":3}`, "Bob", "Lee", "ru"},
	} {
		user := app.me(t, sender, http.MethodPatch, step.body)["user"].(map[string]any)
		if user["first_name"] != step.first || user["last_name"] != step.last || user["locale"] != step.locale || user["email"] != testutil.User2.Email {
			t.Errorf("%s: %v, want %+v", step.body, user, step)
		}
	}
	if app.me(t, sender, http.MethodGet, "")["server_admin"] != false {
		t.Error("the user became an administrator of the server")
	}

	for _, body := range []string{`{}`, `{"first_name":" "}`, `{"last_name":""}`, `{"first_name":"` + strings.Repeat("a", 101) + `"}`, `{"locale":"xx"}`, `{`} {
		app.assert(t, sender, http.MethodPatch, "/v1/users/me", body, http.StatusBadRequest, "validation_failed")
	}
	app.assert(t, app.asKey(t, org), http.MethodPatch, "/v1/users/me", `{"first_name":"x"}`, http.StatusForbidden, "forbidden")

	var others int
	if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM "user" WHERE id <> $1 AND (first_name = 'Bob' OR preferred_locale = 'ru')`, testutil.User2.ID).Scan(&others); err != nil || others != 0 {
		t.Errorf("other users changed = %d, %v", others, err)
	}
}
