package server

import (
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/testutil"
)

// routeStand is an app and a function that creates organizations in it.
func routeStand(t *testing.T) (accessApp, func() stand) {
	t.Helper()

	useDataDir(t)
	redis, app, pdf := testutil.UseRedis(t), newAccessApp(t), pdfFile(t)
	return app, func() stand { return app.newStand(t, redis, pdf) }
}

// standPerRow returns a stand for every row of privateRoutes, so that the requests do not meet.
func standPerRow(newStand func() stand) []stand {
	stands := make([]stand, len(privateRoutes))
	for i := range stands {
		stands[i] = newStand()
	}
	return stands
}

var pathParameter = regexp.MustCompile(`:\w+|\{\w+\}`)

// routeKey makes a registered path and a path of the table comparable.
func routeKey(method, path string) string {
	path, _, _ = strings.Cut(path, "?")
	if path != "/" {
		path = strings.TrimSuffix(path, "/")
	}
	return method + " " + pathParameter.ReplaceAllString(path, "{}")
}

// registeredRoutes returns the routes of the app by their key. A handler that is mounted on a
// prefix has the method USE.
func registeredRoutes(app *fiber.App) map[string]string {
	found, paths := map[string]string{}, map[string]bool{}
	for _, r := range app.GetRoutes(true) {
		paths[r.Path] = true
		if r.Method != http.MethodHead { // comes with every GET
			found[routeKey(r.Method, r.Path)] = r.Method + " " + r.Path
		}
	}
	prefixes := map[string]bool{}
	for _, r := range app.GetRoutes() {
		prefixes[r.Path] = !paths[r.Path]
	}
	for prefix, mounted := range prefixes {
		below := func(path string) bool {
			return path != prefix && strings.HasPrefix(path, strings.TrimSuffix(prefix, "/")+"/")
		}
		// A prefix with something below it is middleware. The others answer themselves.
		if mounted && !slices.ContainsFunc(slices.Collect(maps.Keys(prefixes)), below) {
			found[routeKey("USE", prefix)] = "USE " + prefix
		}
	}
	return found
}

func TestRoutes_AllCovered(t *testing.T) {
	listed := map[string]bool{}
	list := func(method, path string) {
		key := routeKey(method, path)
		if listed[key] {
			t.Errorf("%s %s is in the table twice", method, path)
		}
		listed[key] = true
	}
	for _, r := range privateRoutes {
		list(r.method, r.path)
		if _, ok := rights[r.action]; !ok {
			t.Errorf("%s %s: add the action %s to rights in internal/server/routes_table_test.go", r.method, r.path, r.action)
		}
	}
	for r := range publicRoutes {
		method, path, _ := strings.Cut(r, " ")
		list(method, path)
	}

	registered := registeredRoutes(newApp(testDeps(t)))
	for key, r := range registered {
		if !listed[key] {
			t.Errorf("%s is a new route: add a row to privateRoutes in internal/server/routes_table_test.go, with the action from the matrix of rights and a valid body, or to publicRoutes with the reason", r)
		}
	}
	for key := range listed {
		if registered[key] == "" {
			t.Errorf("%s is in internal/server/routes_table_test.go, but the app has no such route: remove the row", key)
		}
	}
}

func TestRoutes_NoToken401(t *testing.T) {
	app, newStand := routeStand(t)
	s := newStand()
	senders := map[string]struct {
		auth
		code string
	}{
		"nobody":                     {auth{}, "unauthorized"},
		"broken token":               {auth{"Authorization", "Bearer x"}, "unauthorized"},
		"unknown key":                {auth{"X-API-Key", "x"}, "unauthorized"},
		"not a member":               {as(t, testutil.User1, s.id("organization")), "session_revoked"},
		"server admin, not a member": {as(t, testutil.AdminUser, s.id("organization")), "session_revoked"},
	}

	before := app.data(t, "")
	for name, sender := range senders {
		for _, r := range privateRoutes {
			got := app.send(t, sender.auth, r.method, s.fill(t, r.path, "owner"), s.fill(t, r.body, "owner"))
			if got.status != http.StatusUnauthorized || got.Code != sender.code {
				t.Errorf("%s: %s %s: %d %s, want 401 %s", name, r.method, r.path, got.status, got.body, sender.code)
			}
		}
	}
	app.assertUnchanged(t, "requests without a sign-in", "", before)

	for r := range publicRoutes {
		if r == "POST /v1/auth/refresh" {
			continue // its sign-in is the cookie, without which it answers 401
		}
		method, path, _ := strings.Cut(r, " ")
		if method == "USE" {
			method, path = http.MethodGet, path+"/x"
		}
		if got := app.send(t, auth{}, method, pathParameter.ReplaceAllString(path, "x"), ""); got.status == http.StatusUnauthorized {
			t.Errorf("%s: %d %s, but it is in the list of public routes", r, got.status, got.body)
		}
	}
}

func TestRoutes_ViewerWrites403(t *testing.T) { assertRights(t, "viewer") }

func TestRoutes_APIKey(t *testing.T) { assertRights(t, "key") }

// The last sender is a viewer who administers the server.
func TestRoutes_OtherRoles(t *testing.T) {
	for _, sender := range []string{"member", "admin", "owner", "server"} {
		t.Run(sender, func(t *testing.T) { assertRights(t, sender) })
	}
}

// Lists without a name or an id of the organization. The one of the jobs is for all of them.
var nameless = map[string]bool{
	"/v1/stats": true, "/v1/settings/i18n/locales": true, "/v1/server/settings": true, "/v1/server/settings/tsa": true, "/v1/server/settings/oidc": true, "/v1/server/jobs": true,
	"/v1/server/status": true, "/v1/server/settings/registration": true,
	"/v1/settings/signing-keys/{signing}/certificate": true,
	"/v1/settings/documents":                          true, // only numbers
}

// assertRights sends every request to the own organization. It is refused or it succeeds, as the
// matrix says. The success shows that the path and the body are right, so that a 403 or a 404 of
// the other tests has the right reason.
func assertRights(t *testing.T, sender string) {
	t.Helper()

	app, newStand := routeStand(t)
	stands := standPerRow(newStand)
	send := func(i int) answer {
		s, r := stands[i], privateRoutes[i]
		return app.send(t, s.auth(t, sender), r.method, s.fill(t, r.path, sender), s.fill(t, r.body, sender))
	}

	before := app.data(t, "")
	for i, r := range privateRoutes {
		if r.allowed(sender) {
			continue
		}
		if got := send(i); got.status != http.StatusForbidden || got.Code != "forbidden" {
			t.Errorf("%s: %s %s: %d %s, want 403", sender, r.method, r.path, got.status, got.body)
		}
	}
	app.assertUnchanged(t, sender+": refused requests", "", before)

	for i, r := range privateRoutes {
		if !r.allowed(sender) {
			continue
		}
		app.useMail(t) // the settings of the server replace it
		// The only owner of a stand cannot leave it: the guest becomes a second one.
		if sender == "owner" && r.path == "/v1/members/leave" {
			app.exec(t, stands[i].fill(t, `UPDATE organization_member SET role = 'owner' WHERE id = '{membership}'`, ""))
		}
		got, refusal := send(i), refusedByEnvironment[r.method+" "+r.path]
		switch {
		case refusal != "":
			if !strings.Contains(got.body, refusal) {
				t.Errorf("%s: %s %s: %d %s, want %q", sender, r.method, r.path, got.status, got.body, refusal)
			}
		case got.status >= http.StatusMultipleChoices:
			t.Errorf("%s: %s %s: %d %s, want a success", sender, r.method, r.path, got.status, got.body)
		case r.method == http.MethodGet && !nameless[r.path] && !strings.Contains(got.body, stands[i].mark):
			t.Errorf("%s: %s %s: %s, want the data of the organization", sender, r.method, r.path, got.body)
		}
	}
}

// foreignRequest is a request to a route by a sender who works in another organization.
type foreignRequest struct {
	route
	stand  stand  // of the sender
	object string // the one of the foreign organization, empty if there is none
}

// sendForeign names the foreign organization wherever a client can, and expects no answer that shows it.
func (a accessApp) sendForeign(t *testing.T, r foreignRequest, sender string, foreign stand) answer {
	t.Helper()

	id, path, body := foreign.id("organization"), r.path, r.body
	if r.object != "" {
		value := foreign.fill(t, r.object, "")
		path, body = strings.ReplaceAll(path, r.object, value), strings.ReplaceAll(body, r.object, value)
	}
	if rest, ok := strings.CutPrefix(body, `{"`); ok {
		body = `{"organization_id":"` + id + `","` + rest
	}
	path, query, _ := strings.Cut(r.stand.fill(t, path, sender), "?")
	path += "?organization_id=" + id + "&" + query

	got := a.send(t, r.stand.auth(t, sender), r.method, path, r.stand.fill(t, body, sender), "X-Organization-ID", id)
	if strings.Contains(got.body, foreign.mark) {
		t.Errorf("%s %s, foreign %s: %d %s shows the foreign organization", r.method, r.path, r.object, got.status, got.body)
	}
	return got
}

func TestRoutes_ForeignOrg404(t *testing.T) {
	app, newStand := routeStand(t)
	foreign := newStand()

	for name, sender := range map[string]struct{ role, setup string }{
		"owner":         {"owner", ""},
		"key":           {"key", ""},
		"server admin":  {"owner", `UPDATE "user" SET role = 3 WHERE id = '{owner}'`},
		"owner of both": {"owner", `INSERT INTO organization_member (organization_id, user_id, role) VALUES ('` + foreign.id("organization") + `', '{owner}', 'owner')`},
	} {
		t.Run(name, func(t *testing.T) {
			app.useMail(t) // the settings of the server replace it
			var toForeign, toOwn []foreignRequest
			for i, s := range standPerRow(newStand) {
				r := privateRoutes[i]
				if name == "owner of both" && strings.HasPrefix(r.path, "/v1/organizations") && r.action == authz.ProfileManage {
					continue // the list and the switch are for all organizations of the person
				}
				if name == "server admin" && r.path == "/v1/server/jobs" {
					continue // the jobs belong to the server
				}
				if sender.setup != "" {
					app.exec(t, s.fill(t, sender.setup, ""))
				}
				toOwn = append(toOwn, foreignRequest{r, s, ""})
				for _, object := range r.objects() {
					if r.allowed(sender.role) {
						toForeign = append(toForeign, foreignRequest{r, s, object})
					}
				}
			}

			before := app.data(t, "")
			for _, r := range toForeign {
				if got := app.sendForeign(t, r, sender.role, foreign); got.status != http.StatusNotFound || got.Code != "not_found" {
					t.Errorf("%s %s, foreign %s: %d %s, want 404", r.method, r.path, r.object, got.status, got.body)
				}
			}
			app.assertUnchanged(t, "requests to foreign objects", "", before)

			before = app.data(t, foreign.mark)
			for _, r := range toOwn {
				app.sendForeign(t, r, sender.role, foreign)
			}
			app.assertUnchanged(t, "requests to own objects", foreign.mark, before)
		})
	}
}

func TestRoutes_BadUUID404(t *testing.T) {
	app, newStand := routeStand(t)
	const missing = "00000000-0000-0000-0000-000000000000"
	long := strings.Repeat("a", 2000)
	ids := map[string]string{"not-a-uuid": "not-a-uuid", "%20": " ", "%00": `\u0000`, missing: missing, long: long} // in a path and in JSON

	stands := standPerRow(newStand)
	before := app.data(t, "")
	for i, r := range privateRoutes {
		if !r.allowed("owner") {
			continue // 403 for every id, see TestJobRetry_OnlyDead
		}
		s := stands[i]
		objects := r.objects()
		if strings.Contains(r.body, "{token}") {
			objects = append(objects, "{token}")
		}
		for _, object := range objects {
			for inPath, inBody := range ids {
				path, body := strings.ReplaceAll(r.path, object, inPath), strings.ReplaceAll(r.body, object, inBody)
				got := app.send(t, s.auth(t, "owner"), r.method, s.fill(t, path, "owner"), s.fill(t, body, "owner"))
				want := http.StatusNotFound
				if inPath == "%00" && strings.Contains(r.body, object) {
					want = http.StatusBadRequest // no text of a body may have a zero byte
				}
				if got.status != want {
					t.Errorf("%s %s, %s = %.40q: %d %s, want %d", r.method, r.path, object, inPath, got.status, got.body, want)
				}
			}
		}
	}
	app.assertUnchanged(t, "requests with a broken id", "", before)
}
