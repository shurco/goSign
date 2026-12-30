package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

func TestRequire_ViewerForbidden(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	viewer := as(t, testutil.User2, org)

	app.assert(t, viewer, http.MethodGet, "/v1/templates", "", http.StatusOK, "")
	app.assert(t, viewer, http.MethodPost, "/v1/templates", `{"name":"x"}`, http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodPost, "/v1/signing-links", `{}`, http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodGet, "/v1/settings/webhooks", "", http.StatusForbidden, "forbidden")

	// The role is read from the database on every request.
	app.exec(t, `UPDATE organization_member SET role = 'member' WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID)
	app.assert(t, viewer, http.MethodPost, "/v1/templates", `{"name":"x"}`, http.StatusCreated, "")
}

// The token of a removed member is still valid. The app refreshes it and gets the personal organization.
func TestProtected_RemovedMember(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)

	s := issue(t, org)
	member := s.auth()
	app.assert(t, member, http.MethodGet, "/v1/templates", "", http.StatusOK, "")

	app.assert(t, as(t, testutil.User1, org), http.MethodDelete, membersPath+"/"+app.memberID(t, org, testutil.User2.ID), "", http.StatusOK, "")
	app.assert(t, member, http.MethodGet, "/v1/templates", "", http.StatusUnauthorized, "session_revoked")

	app.assertAlive(t, "refreshed session", sessionFrom(t, app.refresh(t, s.Refresh)))
}

func TestProtected_ArchivedOrg(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	member, key := as(t, testutil.User2, org), app.asKey(t, org)
	for _, sender := range []auth{member, key} {
		app.assert(t, sender, http.MethodGet, "/v1/templates", "", http.StatusOK, "")
	}

	app.exec(t, `UPDATE organization SET archived_at = now() WHERE id = $1`, org)

	app.assert(t, member, http.MethodGet, "/v1/templates", "", http.StatusUnauthorized, "session_revoked")
	app.assert(t, key, http.MethodGet, "/v1/templates", "", http.StatusUnauthorized, "unauthorized")
}

func TestProtected_ArchivedUser(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User2, "")

	app.exec(t, `UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.User2.ID)

	app.assert(t, user, http.MethodGet, "/v1/templates", "", http.StatusUnauthorized, "session_revoked")
}

func TestProtected_TokenWithoutOrganization(t *testing.T) {
	app := newAccessApp(t)

	app.assert(t, as(t, testutil.FixtureUser{ID: testutil.User1.ID}, ""), http.MethodGet, "/v1/users/me", "", http.StatusUnauthorized, "unauthorized")
}

// A failed read of the role is an error of the server, not an answer about rights.
func TestProtected_DatabaseFailure(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	app.pool.Close()

	app.assert(t, admin, http.MethodGet, "/v1/server/settings", "", http.StatusInternalServerError, "internal")
}

// The answer of one sender must never go to another one, whatever header they send.
func TestNoIdempotencyReplay(t *testing.T) {
	app := newAccessApp(t)
	header := []string{"X-Idempotency-Key", uuid.NewString()}

	first := app.send(t, as(t, testutil.User1, ""), http.MethodPost, "/v1/templates", `{"name":"private"}`, header...)
	if first.status != http.StatusCreated {
		t.Fatalf("first request: %d %s", first.status, first.body)
	}

	if got := app.send(t, auth{}, http.MethodPost, "/v1/templates", `{"name":"x"}`, header...); got.status != http.StatusUnauthorized {
		t.Errorf("no token: %d %s, want 401", got.status, got.body)
	}
	second := app.send(t, as(t, testutil.User2, ""), http.MethodPost, "/v1/templates", `{"name":"mine"}`, header...)
	if second.status != http.StatusCreated || strings.Contains(second.body, "private") {
		t.Errorf("second user: %d %s, want an own template", second.status, second.body)
	}
}

const fixtureTemplate = "00c95859-98ef-42cd-a801-2023b75a9431" // of the administrator, with three signers

func TestSubmissionsBulk_OwnTemplate(t *testing.T) {
	app := newAccessApp(t)

	got := app.send(t, as(t, testutil.AdminUser, ""), http.MethodPost, "/v1/submissions/bulk", `{"template_id":"`+fixtureTemplate+`","submitters":[{"name":"A"},{"name":"B"}]}`)
	if got.status != http.StatusOK || !strings.Contains(got.body, `"total_created":2`) {
		t.Errorf("bulk: %d %s, want two documents", got.status, got.body)
	}
	var own int
	if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM submission WHERE organization_id = $1`, testutil.AdminUser.OrganizationID).Scan(&own); err != nil || own != 2 {
		t.Errorf("documents in the organization = %d, %v, want 2", own, err)
	}
}

func TestAPIKey_CreatesSigningLink(t *testing.T) {
	useFixturePages(t)
	app := newAccessApp(t)
	org := testutil.AdminUser.OrganizationID // owns the template of the fixtures
	const body = `{"template_id":"` + fixtureTemplate + `","submitters":[{"name":"A"},{"name":"B"},{"name":"C"}]}`

	var created struct {
		SubmissionID string `json:"submission_id"`
		Links        []struct {
			Slug string `json:"slug"`
		} `json:"links"`
	}
	key := app.asKey(t, org)
	got := app.send(t, key, http.MethodPost, "/v1/signing-links", body)
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
		t.Fatalf("create: %d %s", got.status, got.body)
	}

	var owned, authorless bool
	err := app.pool.QueryRow(t.Context(), `
		SELECT d.organization_id = $2, d.created_by IS NULL AND e.body->'actor'->>'kind' = 'api_key'
		FROM document d JOIN document_event e ON e.document_id = d.id AND e.type = 'document.created'
		WHERE d.id = $1
	`, created.SubmissionID, org).Scan(&owned, &authorless)
	if err != nil || !owned || !authorless {
		t.Errorf("in the organization = %t, without an author = %t, %v, want both", owned, authorless, err)
	}
	app.assert(t, key, http.MethodGet, "/v1/signing-links/"+created.SubmissionID, "", http.StatusOK, "")

	if public := app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+created.Links[0].Slug, ""); public.status != http.StatusOK || strings.Contains(public.body, org) {
		t.Errorf("signer: %d %s, want the document without the id of the organization", public.status, public.body)
	}

	foreign := app.asKey(t, testutil.User1.OrganizationID)
	app.assert(t, foreign, http.MethodGet, "/v1/signing-links/"+created.SubmissionID, "", http.StatusNotFound, "not_found")
}

// PostgreSQL stores neither a zero byte nor broken UTF-8, which must not end in an error of the server.
func TestBrokenText_Refused(t *testing.T) {
	useFixturePages(t)
	app := newAccessApp(t)
	owner := as(t, testutil.AdminUser, "")
	documents, templates := app.documentData(t), app.templateData(t)

	for _, r := range []struct{ method, path, body string }{
		{http.MethodPost, "/v1/templates", `{"name":"a\u0000"}`},
		{http.MethodPut, "/v1/templates/" + fixtureTemplate, `{"name":"a\u0000"}`},
		{http.MethodPost, "/v1/submissions/bulk", `{"template_id":"` + fixtureTemplate + `","submitters":[{"name":"a\u0000"}]}`},
		{http.MethodPost, "/v1/auth/signin", `{"email":"a\u0000@example.com","password":"x"}`},
		{http.MethodGet, "/v1/templates?query=a%00", ""},
		{http.MethodGet, "/v1/settings/email/templates?locale=%00", ""},
		{http.MethodPost, verifyPath, `{"token":"\u0000"}`},
		{http.MethodGet, "/v1/templates?query=%ff", ""},
		{http.MethodGet, "/v1/settings/email/templates?locale=%ff", ""},
	} {
		app.assert(t, owner, r.method, r.path, r.body, http.StatusBadRequest, "validation_failed")
	}
	if app.documentData(t) != documents || app.templateData(t) != templates {
		t.Error("a refused request changed the data")
	}

	// The same letters after a backslash are an ordinary text.
	if got := app.send(t, owner, http.MethodPost, "/v1/templates", `{"name":"a\\u0000"}`); got.status != http.StatusCreated || !strings.Contains(got.body, `"name":"a\\u0000"`) {
		t.Errorf("backslash: %d %s, want the template", got.status, got.body)
	}
	app.assert(t, owner, http.MethodGet, "/v1/templates?query=%2500", "", http.StatusOK, "")

	// No object has such an id or name.
	for _, path := range []string{"/v1/settings/webhooks/\xff", "/v1/settings/email/templates/\xff"} {
		app.assert(t, owner, http.MethodGet, path, "", http.StatusNotFound, "not_found")
	}

	// The page of a customer may add a parameter in another encoding to what is not the API.
	doc := app.newDocument(t, owner, fixtureTemplate, 3)
	for _, path := range []string{"/health", "/embed/" + doc.Links[0].Slug} {
		app.assert(t, auth{}, http.MethodGet, path+"?name=%ff", "", http.StatusOK, "")
	}
	app.assert(t, auth{}, http.MethodGet, "/drive/pages/missing?name=%ff", "", http.StatusNotFound, "not_found")

	// The decoder replaces broken UTF-8, also half of a pair of surrogates.
	for _, name := range []string{"a\xff", `a\ud800`} {
		app.assert(t, owner, http.MethodPost, "/v1/templates", `{"name":"`+name+`"}`, http.StatusCreated, "")
		app.assert(t, owner, http.MethodPut, "/v1/templates/"+fixtureTemplate, `{"name":"`+name+`"}`, http.StatusOK, "")
		app.assert(t, owner, http.MethodPut, "/v1/settings/branding", `{"branding":{"company_name":"`+name+`"}}`, http.StatusOK, "")
	}
}
