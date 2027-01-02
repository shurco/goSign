package server

import (
	"maps"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

// A route that does not answer 403 to a member whose role has no right at all has no authz.Require.
// TestRoutes_AllCovered makes every route either a row of privateRoutes or a public one with a reason,
// so no route is open by mistake.
func TestRoutes_NoUnguardedRoute(t *testing.T) {
	app, newStand := routeStand(t)
	app.exec(t, `ALTER TABLE organization_member DROP CONSTRAINT organization_member_role_check`) // only in this database
	stands := standPerRow(newStand)
	for _, s := range stands {
		app.exec(t, s.fill(t, `UPDATE organization_member SET role = 'nobody' WHERE user_id = '{viewer}'`, ""))
	}

	before := app.data(t, "")
	for i, r := range privateRoutes {
		s := stands[i]
		got := app.send(t, s.auth(t, "viewer"), r.method, s.fill(t, r.path, "viewer"), s.fill(t, r.body, "viewer"))
		if got.status != http.StatusForbidden || got.Code != "forbidden" {
			t.Errorf("%s %s: %d %s, want 403: does the route have authz.Require?", r.method, r.path, got.status, got.body)
		}
	}
	app.assertUnchanged(t, "requests without any right", "", before)
}

// The list of /v1/users/me is the table of rights, in routes_table_test.go written out once more.
func TestMe_PermissionsMatchPolicy(t *testing.T) {
	app, newStand := routeStand(t)
	s := newStand()

	for _, sender := range []string{"viewer", "member", "admin", "owner", "server"} {
		want := []any{}
		for _, action := range slices.Sorted(maps.Keys(rights)) {
			if (route{action: action}).allowed(sender) {
				want = append(want, string(action))
			}
		}
		if got := app.me(t, s.auth(t, sender), http.MethodGet, "")["permissions"]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", sender, got, want)
		}
	}
}

// The same token has other rights as soon as the role in the database is another one.
func TestRoleChange_NextRequest(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	sender := as(t, testutil.User2, org)

	for _, step := range []struct {
		role   models.OrganizationRole
		status int
		code   string
	}{
		{models.OrganizationRoleViewer, http.StatusForbidden, "forbidden"},
		{models.OrganizationRoleMember, http.StatusCreated, ""},
		{models.OrganizationRoleViewer, http.StatusForbidden, "forbidden"},
	} {
		app.exec(t, `UPDATE organization_member SET role = $1 WHERE organization_id = $2 AND user_id = $3`, step.role, org, testutil.User2.ID)
		app.assert(t, sender, http.MethodPost, "/v1/templates", `{"name":"x"}`, step.status, step.code)

		permissions, _ := app.me(t, sender, http.MethodGet, "")["permissions"].([]any)
		if got := slices.Contains(permissions, any("template.write")); got != (step.code == "") {
			t.Errorf("%s: template.write in permissions = %t", step.role, got)
		}
	}
}

// A key has the rights of its role in the same matrix, and a new role of it counts at once.
func TestAPIKey_FollowsMatrix(t *testing.T) {
	app := newAccessApp(t)
	org := testutil.User1.OrganizationID
	key := app.asKey(t, org)

	for _, step := range []struct {
		role          models.OrganizationRole
		export, write int
	}{
		{models.OrganizationRoleAdmin, http.StatusOK, http.StatusCreated},
		{models.OrganizationRoleMember, http.StatusForbidden, http.StatusCreated},
		{models.OrganizationRoleViewer, http.StatusForbidden, http.StatusForbidden},
	} {
		app.exec(t, `UPDATE api_key SET role = $1 WHERE organization_id = $2`, step.role, org)
		for _, r := range []struct {
			method, path, body string
			want               int
		}{
			{http.MethodGet, "/v1/templates", "", http.StatusOK},
			{http.MethodPost, "/v1/templates", `{"name":"x"}`, step.write},
			{http.MethodGet, "/v1/exports", "", step.export},
			{http.MethodGet, "/v1/settings/embed", "", http.StatusForbidden}, // no key, whatever its role
		} {
			code := ""
			if r.want == http.StatusForbidden {
				code = "forbidden"
			}
			app.assert(t, key, r.method, r.path, r.body, r.want, code)
		}
	}
}
