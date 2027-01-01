package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

// A key with the role viewer reads what a viewer reads, and changes nothing.
func TestAPIKey_ViewerCannotWrite(t *testing.T) { assertKeyRole(t, "viewer") }

func TestAPIKey_MemberRights(t *testing.T) { assertKeyRole(t, "member") }

// assertKeyRole sends every private route with a key of the role. It is refused unless both a key
// and a person with the role may use the route. TestRoutes_APIKey has the role admin.
func assertKeyRole(t *testing.T, role string) {
	t.Helper()

	app, newStand := routeStand(t)
	stands := standPerRow(newStand)
	for _, s := range stands {
		app.exec(t, s.fill(t, `UPDATE api_key SET role = '`+role+`' WHERE id = '{key}'`, ""))
	}
	send := func(i int) answer {
		s, r := stands[i], privateRoutes[i]
		return app.send(t, s.auth(t, "key"), r.method, s.fill(t, r.path, "key"), s.fill(t, r.body, "key"))
	}
	allowed := func(r route) bool { return r.allowed("key") && r.allowed(role) }

	before := app.data(t, "")
	for i, r := range privateRoutes {
		if allowed(r) {
			continue
		}
		if got := send(i); got.status != http.StatusForbidden || got.Code != "forbidden" {
			t.Errorf("%s key: %s %s: %d %s, want 403", role, r.method, r.path, got.status, got.body)
		}
	}
	app.assertUnchanged(t, role+" key: refused requests", "", before)

	for i, r := range privateRoutes {
		if !allowed(r) {
			continue
		}
		if got := send(i); got.status == http.StatusForbidden || got.status == http.StatusUnauthorized {
			t.Errorf("%s key: %s %s: %d %s, want it to pass", role, r.method, r.path, got.status, got.body)
		}
		if role == "viewer" && r.method != http.MethodGet {
			t.Errorf("%s %s: a viewer key may change something", r.method, r.path)
		}
	}
}

func TestAPIKeys_RoleAndHint(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	admin := as(t, testutil.User2, org)
	const path = "/v1/settings/api"

	create := func(body string) (key string, saved models.APIKey) {
		t.Helper()
		got := app.send(t, admin, http.MethodPost, path, body)
		var created struct {
			Key    string        `json:"key"`
			APIKey models.APIKey `json:"api_key"`
		}
		if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
			t.Fatalf("create %s: %d %s", body, got.status, got.body)
		}
		return created.Key, created.APIKey
	}

	for body, want := range map[string]models.OrganizationRole{
		`{"name":"plain"}`:                     models.OrganizationRoleViewer,
		`{"name":"write","role":"member"}`:     models.OrganizationRoleMember,
		`{"name":"everything","role":"admin"}`: models.OrganizationRoleAdmin,
	} {
		key, saved := create(body)
		if !strings.HasPrefix(key, "fm_live_") || len(key) != len("fm_live_")+43 || saved.Hint != key[len(key)-4:] || saved.Role != want {
			t.Errorf("%s: key of %d characters, hint %q, role %q, want %q", body, len(key), saved.Hint, saved.Role, want)
		}
		list := app.send(t, admin, http.MethodGet, path, "")
		if !strings.Contains(list.body, `"hint":"`+saved.Hint+`"`) || strings.Contains(list.body, key) {
			t.Errorf("list: %s", list.body)
		}
	}

	app.assert(t, admin, http.MethodPost, path, `{"name":"x","role":"owner"}`, http.StatusBadRequest, "validation_failed")

	// Who cannot manage keys cannot make one, of any role.
	for _, role := range []models.OrganizationRole{models.OrganizationRoleViewer, models.OrganizationRoleMember} {
		low := as(t, testutil.User2, app.organization(t, role))
		for _, wanted := range []string{"viewer", "member", "admin"} {
			app.assert(t, low, http.MethodPost, path, `{"name":"x","role":"`+wanted+`"}`, http.StatusForbidden, "forbidden")
		}
	}
	// A key cannot make keys, whatever its role.
	key, _ := create(`{"name":"admin key","role":"admin"}`)
	app.assert(t, auth{"X-API-Key", key}, http.MethodPost, path, `{"name":"x"}`, http.StatusForbidden, "forbidden")
}
