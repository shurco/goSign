package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/testutil"
)

func TestRequire_ViewerForbidden(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	viewer := as(t, testutil.User2, org)

	app.assert(t, viewer, http.MethodGet, "/v1/templates/search", "", http.StatusOK, "")
	app.assert(t, viewer, http.MethodPost, "/v1/templates/empty", `{"name":"x"}`, http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodPost, "/v1/signing-links", `{}`, http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodGet, "/v1/settings/webhooks", "", http.StatusForbidden, "forbidden")

	// The role is read from the database on every request.
	app.exec(t, `UPDATE organization_member SET role = 'member' WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID)
	app.assert(t, viewer, http.MethodPost, "/v1/templates/empty", `{"name":"x"}`, http.StatusCreated, "")
}

// The token of a removed member is still valid. The app refreshes it and gets the personal organization.
func TestProtected_RemovedMember(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)

	user, err := queries.DB.GetUserByID(t.Context(), testutil.User2.ID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	access, refresh, err := services.IssueAuthTokens(user, org, time.Now())
	if err != nil {
		t.Fatalf("issue tokens: %v", err)
	}
	member := auth{"Authorization", "Bearer " + access}
	app.assert(t, member, http.MethodGet, "/v1/templates/search", "", http.StatusOK, "")

	if err := queries.NewOrganizationQueries(app.pool).RemoveOrganizationMember(t.Context(), org, user.ID); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	app.assert(t, member, http.MethodGet, "/v1/templates/search", "", http.StatusUnauthorized, "session_revoked")

	refreshed := app.send(t, auth{}, http.MethodPost, "/v1/auth/refresh", `{"refresh_token":"`+refresh+`"}`)
	var tokens struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(refreshed.Data, &tokens); err != nil {
		t.Fatalf("refresh: %d %s", refreshed.status, refreshed.body)
	}
	app.assert(t, auth{"Authorization", "Bearer " + tokens.AccessToken}, http.MethodGet, "/v1/templates/search", "", http.StatusOK, "")
}

func TestProtected_ArchivedOrg(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	member, key := as(t, testutil.User2, org), app.asKey(t, org)
	for _, sender := range []auth{member, key} {
		app.assert(t, sender, http.MethodGet, "/v1/templates/search", "", http.StatusOK, "")
	}

	app.exec(t, `UPDATE organization SET archived_at = now() WHERE id = $1`, org)

	app.assert(t, member, http.MethodGet, "/v1/templates/search", "", http.StatusUnauthorized, "session_revoked")
	app.assert(t, key, http.MethodGet, "/v1/templates/search", "", http.StatusUnauthorized, "unauthorized")
}

func TestProtected_ArchivedUser(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User2, "")

	app.exec(t, `UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.User2.ID)

	app.assert(t, user, http.MethodGet, "/v1/templates/search", "", http.StatusUnauthorized, "session_revoked")
}

// A refresh token names neither the user nor the organization in the claims of an access token.
func TestProtected_TokenWithoutOrganization(t *testing.T) {
	app := newAccessApp(t)
	refresh, err := middleware.CreateRefreshToken(testutil.User1.ID)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}

	app.assert(t, auth{"Authorization", "Bearer " + refresh}, http.MethodGet, "/v1/users/me", "", http.StatusUnauthorized, "unauthorized")
	app.assert(t, as(t, testutil.FixtureUser{ID: testutil.User1.ID}, ""), http.MethodGet, "/v1/users/me", "", http.StatusUnauthorized, "unauthorized")
}

// A failed read of the role is an error of the server, not an answer about rights.
func TestProtected_DatabaseFailure(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	app.pool.Close()

	app.assert(t, admin, http.MethodGet, "/v1/settings", "", http.StatusInternalServerError, "internal")
}

func TestAPIKey_CannotManageKeys(t *testing.T) {
	app := newAccessApp(t)
	org := testutil.User1.AccountID
	key := app.asKey(t, org)

	var id string
	if err := app.pool.QueryRow(t.Context(), `SELECT id FROM api_key WHERE organization_id = $1`, org).Scan(&id); err != nil {
		t.Fatalf("get key: %v", err)
	}

	for _, r := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/settings/api", ""},
		{http.MethodPost, "/v1/settings/api", `{"name":"second"}`},
		{http.MethodPatch, "/v1/settings/api/" + id, `{"enabled":false}`},
		{http.MethodDelete, "/v1/settings/api/" + id, ""},
		{http.MethodPost, "/v1/company/" + org + "/members/invite", `{"email":"x@example.com","role":"member"}`},
		{http.MethodPut, "/v1/company/" + org, `{"name":"x"}`},
		{http.MethodGet, "/v1/settings", ""},
		{http.MethodGet, "/v1/users/me", ""},
	} {
		app.assert(t, key, r.method, r.path, r.body, http.StatusForbidden, "forbidden")
	}

	var keys int
	if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM api_key WHERE enabled`).Scan(&keys); err != nil {
		t.Fatalf("count keys: %v", err)
	}
	if keys != 1 {
		t.Errorf("enabled keys = %d, want 1", keys)
	}
}

// The answer of one sender must never go to another one, whatever header they send.
func TestNoIdempotencyReplay(t *testing.T) {
	app := newAccessApp(t)
	header := []string{"X-Idempotency-Key", uuid.NewString()}

	first := app.send(t, as(t, testutil.User1, ""), http.MethodPost, "/v1/templates/empty", `{"name":"private"}`, header...)
	if first.status != http.StatusCreated {
		t.Fatalf("first request: %d %s", first.status, first.body)
	}

	if got := app.send(t, auth{}, http.MethodPost, "/v1/templates/empty", `{"name":"x"}`, header...); got.status != http.StatusUnauthorized {
		t.Errorf("no token: %d %s, want 401", got.status, got.body)
	}
	second := app.send(t, as(t, testutil.User2, ""), http.MethodPost, "/v1/templates/empty", `{"name":"mine"}`, header...)
	if second.status != http.StatusCreated || strings.Contains(second.body, "private") {
		t.Errorf("second user: %d %s, want an own template", second.status, second.body)
	}
}

func TestAPIKey_CreatesSigningLink(t *testing.T) {
	app := newAccessApp(t)
	org := testutil.AdminUser.AccountID // owns the template of the fixtures
	const body = `{"template_id":"00c95859-98ef-42cd-a801-2023b75a9431","submitters":[{"name":"A"},{"name":"B"},{"name":"C"}]}`

	var created struct {
		SubmissionID string `json:"submission_id"`
	}
	key := app.asKey(t, org)
	got := app.send(t, key, http.MethodPost, "/v1/signing-links", body)
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
		t.Fatalf("create: %d %s", got.status, got.body)
	}

	var owned, authorless bool
	err := app.pool.QueryRow(t.Context(), `
		SELECT s.organization_id = $2, s.created_by_user_id IS NULL AND e.actor_id IS NULL
		FROM submission s JOIN event e ON e.resource_id = s.id AND e.type = 'submission.created'
		WHERE s.id = $1
	`, created.SubmissionID, org).Scan(&owned, &authorless)
	if err != nil || !owned || !authorless {
		t.Errorf("in the organization = %t, without an author = %t, %v, want both", owned, authorless, err)
	}
	app.assert(t, key, http.MethodGet, "/v1/signing-links/"+created.SubmissionID, "", http.StatusOK, "")

	foreign := app.asKey(t, testutil.User1.AccountID)
	app.assert(t, foreign, http.MethodPost, "/v1/signing-links", body, http.StatusNotFound, "not_found")
	app.assert(t, foreign, http.MethodGet, "/v1/signing-links/"+created.SubmissionID, "", http.StatusNotFound, "not_found")
}

// A key has no user, which must not break the lists that are still made for a user.
func TestAPIKey_ReadsWithoutUser(t *testing.T) {
	app := newAccessApp(t)
	key := app.asKey(t, testutil.User1.AccountID)

	for _, path := range []string{
		"/v1/stats", "/v1/events", "/v1/signing-links", "/v1/templates/search", "/v1/templates/folders",
		"/v1/company/" + testutil.User1.AccountID + "/members",
	} {
		app.assert(t, key, http.MethodGet, path, "", http.StatusOK, "")
	}
	app.assert(t, key, http.MethodGet, "/v1/company/"+testutil.User2.AccountID, "", http.StatusNotFound, "not_found")
}

// The rights of a route with an organization in the path come from the role in that organization.
func TestPathOrganization(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	path := "/v1/company/" + org

	// Both are owners of the personal organization they work in.
	owner, viewer := as(t, testutil.User1, ""), as(t, testutil.User2, "")
	stranger := as(t, testutil.AdminUser, "") // an administrator of the server has no rights in foreign organizations

	app.assert(t, viewer, http.MethodGet, path, "", http.StatusOK, "")
	app.assert(t, viewer, http.MethodGet, path+"/members", "", http.StatusOK, "")
	app.assert(t, viewer, http.MethodPut, path, `{"name":"x"}`, http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodDelete, path, "", http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodGet, path+"/invitations", "", http.StatusForbidden, "forbidden")
	app.assert(t, owner, http.MethodPut, path, `{"name":"Acme 2"}`, http.StatusOK, "")
	app.assert(t, owner, http.MethodPost, path+"/switch", "", http.StatusForbidden, "forbidden")

	for _, r := range []struct{ method, path string }{
		{http.MethodGet, path},
		{http.MethodPut, path},
		{http.MethodDelete, path},
		{http.MethodPost, path + "/switch"},
		{http.MethodGet, path + "/members"},
		{http.MethodPost, path + "/members/invite"},
		{http.MethodGet, "/v1/company/not-a-uuid"},
	} {
		app.assert(t, stranger, r.method, r.path, `{}`, http.StatusNotFound, "not_found")
	}
}

// Only an owner gives or takes the role of an administrator.
func TestMembers_AdminRole(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	owner, admin := as(t, testutil.User1, org), as(t, testutil.User2, org)
	members := "/v1/company/" + org + "/members"

	id := uuid.NewString()
	app.exec(t, `INSERT INTO organization_member (id, organization_id, user_id, role) VALUES ($1, $2, $3, 'admin')`, id, org, testutil.AdminUser.ID)
	target := members + "/" + id

	app.assert(t, admin, http.MethodPost, members+"/invite", `{"email":"a@example.com","role":"admin"}`, http.StatusForbidden, "forbidden")
	app.assert(t, admin, http.MethodPost, members+"/invite", `{"email":"a@example.com","role":"member"}`, http.StatusCreated, "")
	app.assert(t, admin, http.MethodPut, target+"/role", `{"role":"member"}`, http.StatusForbidden, "forbidden")
	app.assert(t, admin, http.MethodDelete, target, "", http.StatusForbidden, "forbidden")

	app.assert(t, owner, http.MethodPut, target+"/role", `{"role":"member"}`, http.StatusOK, "")
	app.assert(t, admin, http.MethodPut, target+"/role", `{"role":"admin"}`, http.StatusForbidden, "forbidden")
	app.assert(t, admin, http.MethodDelete, target, "", http.StatusOK, "")
}
