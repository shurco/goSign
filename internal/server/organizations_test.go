package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/assets"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/appdir"
)

const (
	organizationsPath = "/v1/organizations"
	user2Password     = "user234"
)

func (a accessApp) switchTo(t *testing.T, s session, orgID string) answer {
	t.Helper()
	return a.send(t, s.auth(), http.MethodPost, organizationsPath+"/"+orgID+"/switch", fmt.Sprintf(`{"refresh_token":%q}`, s.Refresh))
}

func (a accessApp) lastOrganization(t *testing.T, userID string) string {
	t.Helper()

	var id string
	if err := a.pool.QueryRow(t.Context(), `SELECT COALESCE(last_organization_id::text, '') FROM "user" WHERE id = $1`, userID).Scan(&id); err != nil {
		t.Fatalf("read last organization: %v", err)
	}
	return id
}

// organizationData is everything the server stores about organizations, to see that nothing changed.
func (a accessApp) organizationData(t *testing.T) string {
	t.Helper()

	var data string
	err := a.pool.QueryRow(t.Context(), `
		SELECT concat_ws(E'\n',
			(SELECT string_agg(o::text, E'\n' ORDER BY id) FROM organization o),
			(SELECT string_agg(m::text, E'\n' ORDER BY id) FROM organization_member m),
			(SELECT string_agg(i::text, E'\n' ORDER BY id) FROM organization_invitation i),
			(SELECT string_agg(id || last_organization_id::text, E'\n' ORDER BY id) FROM "user"))
	`).Scan(&data)
	if err != nil {
		t.Fatalf("read organizations: %v", err)
	}
	return data
}

func TestSwitch_AnyMember(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	user := testutil.User2

	for _, role := range []models.OrganizationRole{"owner", "admin", "member", "viewer"} {
		t.Run(string(role), func(t *testing.T) {
			org := app.organization(t, role)
			old, other := app.signIn(t, user.Email, user2Password), app.signIn(t, user.Email, user2Password)

			switched := sessionFrom(t, app.switchTo(t, old, org))

			assertOrganization(t, switched, org)
			if got := app.lastOrganization(t, user.ID); got != org {
				t.Errorf("last organization = %s, want %s", got, org)
			}
			assertAnswer(t, "refresh token that was sent", app.refresh(t, old.Refresh), http.StatusUnauthorized, "token_invalid")
			app.assertAlive(t, "another browser", other)

			// The access token lives 15 minutes, so the organization must survive a refresh.
			switched = sessionFrom(t, app.refresh(t, switched.Refresh))
			assertOrganization(t, switched, org)

			home := sessionFrom(t, app.switchTo(t, switched, user.AccountID))
			assertOrganization(t, home, user.AccountID)
			if got := app.lastOrganization(t, user.ID); got != user.AccountID {
				t.Errorf("last organization = %s, want the personal one", got)
			}
		})
	}
}

func TestSwitch_NoRefreshToken(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	path := organizationsPath + "/" + org + "/switch"

	assertOrganization(t, sessionFrom(t, app.send(t, as(t, testutil.User2, ""), http.MethodPost, path, "")), org)
	app.assert(t, as(t, testutil.User2, ""), http.MethodPost, path, `{`, http.StatusBadRequest, "validation_failed")
	app.assert(t, app.asKey(t, org), http.MethodPost, path, "", http.StatusForbidden, "forbidden")
	app.assert(t, auth{}, http.MethodPost, path, "", http.StatusUnauthorized, "unauthorized")
}

func TestSwitch_ForeignOrg(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	archived := app.organization(t, models.OrganizationRoleMember)
	app.exec(t, `UPDATE organization SET archived_at = now() WHERE id = $1`, archived)
	user := app.signIn(t, testutil.User2.Email, user2Password)
	admin := app.signIn(t, testutil.AdminUser.Email, "admin123") // the server role gives no organization
	before := app.organizationData(t)

	for name, org := range map[string]string{
		"foreign": testutil.User1.AccountID, "archived": archived, "missing": uuid.NewString(), "not an id": "abc",
	} {
		assertAnswer(t, name, app.switchTo(t, user, org), http.StatusNotFound, "not_found")
		assertAnswer(t, name+", server admin", app.switchTo(t, admin, org), http.StatusNotFound, "not_found")
	}

	if app.organizationData(t) != before {
		t.Error("a refused switch changed the data")
	}
	app.assertAlive(t, "session after a refused switch", user)
}

func TestSignIn_OpensLastOrg(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	signIn := func() session { return app.signIn(t, testutil.User2.Email, user2Password) }

	first := signIn()
	assertOrganization(t, first, testutil.User2.AccountID)
	sessionFrom(t, app.switchTo(t, first, org))
	assertOrganization(t, signIn(), org)

	app.exec(t, `DELETE FROM organization_member WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID)
	assertOrganization(t, signIn(), testutil.User2.AccountID)
}

func TestCreateOrganization(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User2.Email, user2Password)
	name := strings.Repeat("ы", 100) // the limit is in letters, not in bytes

	got := app.send(t, s.auth(), http.MethodPost, organizationsPath, `{"name":"  `+name+` ","description":"Team"}`)
	var created struct {
		Organization models.Organization `json:"organization"`
	}
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
		t.Fatalf("create: %d %s", got.status, got.body)
	}
	if org := created.Organization; org.Name != name || org.Description != "Team" || org.Personal {
		t.Errorf("organization = %+v", org)
	}

	s = sessionFrom(t, app.switchTo(t, s, created.Organization.ID))
	app.assert(t, s.auth(), http.MethodPut, organizationsPath+"/"+created.Organization.ID, `{"name":"Mine"}`, http.StatusOK, "")

	before := app.organizationData(t)
	for _, body := range []string{`{}`, `{"name":"  "}`, `{"name":"` + name + `ы"}`, `{"name":"x","description":"` + strings.Repeat("d", 501) + `"}`, `{`} {
		app.assert(t, s.auth(), http.MethodPost, organizationsPath, body, http.StatusBadRequest, "validation_failed")
	}
	if app.organizationData(t) != before {
		t.Error("a refused request created something")
	}
}

func TestOrganizations_List(t *testing.T) {
	app := newAccessApp(t)
	acme := app.organization(t, models.OrganizationRoleViewer)
	app.organization(t, models.OrganizationRoleViewer)
	archived := app.organization(t, models.OrganizationRoleViewer)
	app.exec(t, `UPDATE organization SET archived_at = now() WHERE id = $1`, archived)
	app.exec(t, `UPDATE organization SET description = 'Team' WHERE id = $1`, acme)

	got := app.send(t, as(t, testutil.User2, acme), http.MethodGet, organizationsPath, "")
	var list struct {
		Organizations []map[string]any `json:"organizations"`
	}
	if err := json.Unmarshal(got.Data, &list); err != nil || got.status != http.StatusOK {
		t.Fatalf("list: %d %s", got.status, got.body)
	}
	if len(list.Organizations) != 3 {
		t.Fatalf("organizations = %v, want the personal one and two others", list.Organizations)
	}
	for _, org := range list.Organizations {
		delete(org, "created_at")
		want := map[string]any{"id": org["id"], "name": "Acme", "description": "", "role": "viewer", "personal": false, "members_count": 2.0, "current": false}
		switch org["id"] {
		case acme:
			want["description"], want["current"] = "Team", true
		case testutil.User2.AccountID:
			want["name"], want["role"], want["personal"], want["members_count"] = org["name"], "owner", true, 1.0
		}
		if fmt.Sprint(org) != fmt.Sprint(want) {
			t.Errorf("organization = %v, want %v", org, want)
		}
	}
	app.assert(t, app.asKey(t, acme), http.MethodGet, organizationsPath, "", http.StatusForbidden, "forbidden")
}

// An organization that is not the current one answers 404, also to its owner, and nothing changes.
func TestOrganization_OnlyCurrent(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	key := app.asKey(t, testutil.User1.AccountID)
	before := app.organizationData(t)

	for name, sender := range map[string]auth{
		"owner at home": as(t, testutil.User1, ""), "server admin": as(t, testutil.AdminUser, ""), "key": key,
	} {
		for _, id := range []string{org, uuid.NewString(), "abc"} {
			path := organizationsPath + "/" + id
			app.assertNotFound(t, name, sender, []settingsRequest{
				{http.MethodGet, path, ""}, {http.MethodPut, path, `{"name":"Stolen"}`}, {http.MethodDelete, path, ""},
			})
		}
	}
	if app.organizationData(t) != before {
		t.Error("a refused request changed the data")
	}

	path := organizationsPath + "/" + org
	viewer := as(t, testutil.User2, org)
	app.assert(t, viewer, http.MethodGet, path, "", http.StatusOK, "")
	app.assert(t, app.asKey(t, org), http.MethodGet, path, "", http.StatusOK, "")
	app.assert(t, viewer, http.MethodPut, path, `{"name":"x"}`, http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodDelete, path, "", http.StatusForbidden, "forbidden")

	for _, old := range []string{"/v1/company", "/v1/company/" + org, "/v1/company/" + org + "/members"} {
		app.assert(t, viewer, http.MethodGet, old, "", http.StatusNotFound, "not_found")
	}
}

func TestUpdateOrganization(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	admin, path := as(t, testutil.User2, org), organizationsPath+"/"+org

	for _, step := range []struct{ body, name, description, locale string }{
		{`{"name":" Acme 2 ","description":"Team"}`, "Acme 2", "Team", "en"},
		{`{"locale":"de"}`, "Acme 2", "Team", "de"},
		{`{"name":"Acme 3"}`, "Acme 3", "Team", "de"},
		{`{"description":""}`, "Acme 3", "", "de"},
	} {
		got := app.send(t, admin, http.MethodPut, path, step.body)
		var updated struct {
			Organization models.Organization `json:"organization"`
		}
		if err := json.Unmarshal(got.Data, &updated); err != nil || got.status != http.StatusOK {
			t.Fatalf("%s: %d %s", step.body, got.status, got.body)
		}
		if o := updated.Organization; o.ID != org || o.Name != step.name || o.Description != step.description || o.Locale != step.locale {
			t.Errorf("%s: organization = %+v, want %+v", step.body, o, step)
		}
	}

	before := app.organizationData(t)
	for _, body := range []string{`{}`, `{"name":" "}`, `{"locale":"xx"}`, `{"locale":""}`, `{"name":"x","description":"` + strings.Repeat("d", 501) + `"}`} {
		app.assert(t, admin, http.MethodPut, path, body, http.StatusBadRequest, "validation_failed")
	}
	if app.organizationData(t) != before {
		t.Error("a refused request changed the data")
	}

	var changed []string
	if err := app.pool.QueryRow(t.Context(), `SELECT array_agg(id::text) FROM organization WHERE locale = 'de'`).Scan(&changed); err != nil || !slices.Equal(changed, []string{org}) {
		t.Errorf("organizations with the new language = %v, %v, want %s", changed, err, org)
	}
}

// Everybody loses the access at the next request, but the signers can finish.
func TestDeleteOrg_ArchivesAndBlocks(t *testing.T) {
	testutil.UseRedis(t)
	useDataDir(t)
	if err := os.CopyFS(appdir.LcPages(), os.DirFS("../../fixtures/pages")); err != nil {
		t.Fatalf("copy pages: %v", err)
	}
	d := testDeps(t)
	files, err := assets.EnsureOnDisk(t.TempDir())
	if err != nil {
		t.Fatalf("assets: %v", err)
	}
	d.assetsDir = files.Dir
	app := accessApp{App: newApp(d), pool: d.pool}

	org, live := app.organization(t, models.OrganizationRoleMember), app.organization(t, models.OrganizationRoleMember)
	hooks := make(chan string, 10)
	receiver := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { hooks <- r.URL.Path }))
	t.Cleanup(receiver.Close)
	for _, id := range []string{org, live} {
		app.exec(t, `INSERT INTO webhook (organization_id, url, events, secret, enabled) VALUES ($1, $2, '["*"]', 's', true)`, id, receiver.URL+"/"+id)
	}
	app.exec(t, `UPDATE template SET organization_id = $1, folder_id = NULL WHERE id = $2`, org, fixtureTemplate)
	owner, member, key := app.signIn(t, testutil.User1.Email, "user123"), issue(t, org), app.asKey(t, org)
	owner = sessionFrom(t, app.switchTo(t, owner, org))
	doc := app.newDocument(t, owner.auth(), fixtureTemplate, 3)
	token := uuid.NewString()
	err = queries.NewOrganizationQueries(app.pool).CreateOrganizationInvitation(t.Context(), &models.OrganizationInvitation{
		ID: uuid.NewString(), OrganizationID: org, Email: testutil.AdminUser.Email, Role: models.OrganizationRoleAdmin,
		Token: token, ExpiresAt: time.Now().Add(time.Hour), InvitedByID: testutil.User1.ID,
	})
	if err != nil {
		t.Fatalf("invite: %v", err)
	}

	path := organizationsPath + "/" + org
	app.assert(t, member.auth(), http.MethodDelete, path, "", http.StatusForbidden, "forbidden")
	app.assert(t, key, http.MethodDelete, path, "", http.StatusForbidden, "forbidden")
	documents, templates := app.documentData(t), app.templateData(t)
	app.assert(t, owner.auth(), http.MethodDelete, path, "", http.StatusOK, "")

	for name, s := range map[string]session{"owner": owner, "member": member} {
		assertAnswer(t, name, app.send(t, s.auth(), http.MethodGet, "/v1/users/me", ""), http.StatusUnauthorized, "session_revoked")
		assertAnswer(t, name+" switches back", app.switchTo(t, sessionFrom(t, app.refresh(t, s.Refresh)), org), http.StatusNotFound, "not_found")
	}
	assertOrganization(t, app.signIn(t, testutil.User1.Email, "user123"), testutil.User1.AccountID)
	app.assert(t, key, http.MethodGet, "/v1/templates/search", "", http.StatusUnauthorized, "unauthorized")
	app.assert(t, auth{}, http.MethodGet, "/v1/invitations/"+token, "", http.StatusNotFound, "not_found")
	if list := app.send(t, as(t, testutil.User2, ""), http.MethodGet, organizationsPath, ""); strings.Contains(list.body, org) {
		t.Errorf("the archived organization is in the list: %s", list.body)
	}
	if app.documentData(t) != documents || app.templateData(t) != templates {
		t.Error("the documents or templates have changed")
	}

	for _, signer := range doc.Links {
		app.assert(t, auth{}, http.MethodGet, "/v1/public/sign/"+signer.Slug, "", http.StatusOK, "")
		if got := app.sign(t, signer.Slug, "complete"); got.status != http.StatusOK {
			t.Fatalf("sign: %d %s", got.status, got.body)
		}
	}
	if got := app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+doc.Links[0].Slug+"/document", ""); got.status != http.StatusOK || !strings.HasPrefix(got.body, "%PDF") {
		t.Errorf("finished PDF: %d %.200s", got.status, got.body)
	}

	// The same event in an organization that is not archived shows that the webhooks work.
	user := as(t, testutil.User2, live)
	app.sign(t, app.newDocument(t, user, app.newSignable(t, user), 1).Links[0].Slug, "complete")
	select {
	case got := <-hooks:
		if got != "/"+live {
			t.Errorf("a webhook of the archived organization was called: %s", got)
		}
	case <-time.After(10 * time.Second):
		t.Error("no webhook was called")
	}
}

func TestDeleteOrg_Personal(t *testing.T) {
	app := newAccessApp(t)
	before := app.organizationData(t)

	path := organizationsPath + "/" + testutil.User1.AccountID
	app.assert(t, as(t, testutil.User1, ""), http.MethodDelete, path, "", http.StatusConflict, "personal_organization")

	if app.organizationData(t) != before {
		t.Error("the personal organization was changed")
	}
}
