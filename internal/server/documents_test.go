package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/assets"
	"github.com/shurco/gosign/internal/handlers/api"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services/submission"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/appdir"
	"github.com/shurco/gosign/pkg/notification"
)

type link struct {
	ID   string `json:"submitter_id"`
	Slug string `json:"slug"`
}

type document struct {
	ID    string `json:"submission_id"`
	Links []link `json:"links"`
}

// newSignable creates a template with one signer.
func (a accessApp) newSignable(t *testing.T, sender auth) string {
	t.Helper()

	id := a.newTemplate(t, sender)
	a.exec(t, `UPDATE template SET submitters = jsonb_build_array(jsonb_build_object('id', $2::text, 'name', 'First')) WHERE id = $1`, id, uuid.NewString())
	return id
}

func (a accessApp) newDocument(t *testing.T, sender auth, template string, signers int) document {
	t.Helper()

	body := `{"template_id":"` + template + `","submitters":[` + strings.TrimSuffix(strings.Repeat(`{"name":"Signer"},`, signers), ",") + `]}`
	got := a.send(t, sender, http.MethodPost, "/v1/signing-links", body)
	var created document
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
		t.Fatalf("create document: %d %s", got.status, got.body)
	}
	return created
}

// documentData is everything the server stores about documents, to see that nothing changed.
func (a accessApp) documentData(t *testing.T) string {
	t.Helper()

	var data string
	err := a.pool.QueryRow(t.Context(), `
		SELECT concat_ws(E'\n',
			(SELECT string_agg(d::text, E'\n' ORDER BY id) FROM submission d),
			(SELECT string_agg(s::text, E'\n' ORDER BY id) FROM submitter s),
			(SELECT string_agg(e::text, E'\n' ORDER BY id) FROM event e))
	`).Scan(&data)
	if err != nil {
		t.Fatalf("read documents: %v", err)
	}
	return data
}

// events returns "type resource_type resource_id actor" of the stored events, sorted.
func (a accessApp) events(t *testing.T) []string {
	t.Helper()

	rows, err := a.pool.Query(t.Context(), `SELECT concat_ws(' ', type, resource_type, resource_id, actor_id) FROM event`)
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	events, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	slices.Sort(events)
	return events
}

// A foreign document or signer answers like a missing one, and nothing changes.
func TestDocuments_ForeignOrg(t *testing.T) {
	app := newAccessApp(t)
	foreign := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)

	senders := map[string]auth{"user": as(t, testutil.User1, ""), "key": app.asKey(t, testutil.User1.AccountID)}
	before := app.documentData(t)
	for name, sender := range senders {
		for object, ids := range map[string][2]string{
			"foreign": {foreign.ID, foreign.Links[0].ID}, "missing": {uuid.NewString(), uuid.NewString()}, "not an id": {"abc", "abc"},
		} {
			document, signer := `{"submission_id":"`+ids[0]+`"}`, `{"submitter_id":"`+ids[1]+`"}`
			for _, r := range []struct{ method, path, body string }{
				{http.MethodGet, "/v1/submissions/" + ids[0], ""},
				{http.MethodPost, "/v1/submissions/send", document},
				{http.MethodPost, "/v1/submissions/expire", document},
				{http.MethodGet, "/v1/submitters/" + ids[1], ""},
				{http.MethodPost, "/v1/submitters/resend", signer},
				{http.MethodGet, "/v1/signing-links/" + ids[0], ""},
				{http.MethodGet, "/v1/signing-links/" + ids[0] + "/document", ""},
			} {
				if got := app.send(t, sender, r.method, r.path, r.body); got.status != http.StatusNotFound || got.Code != "not_found" {
					t.Errorf("%s, %s: %s %s: %d %s, want 404", name, object, r.method, r.path, got.status, got.body)
				}
			}
		}
		for _, path := range []string{"/v1/signing-links", "/v1/events"} {
			got := app.send(t, sender, http.MethodGet, path, "")
			if got.status != http.StatusOK || !strings.Contains(got.body, `"items":[]`) {
				t.Errorf("%s: GET %s: %d %s, want an empty list", name, path, got.status, got.body)
			}
		}
		// These lists never worked. GET /v1/signing-links is the list of documents.
		for _, path := range []string{"/v1/submissions", "/v1/submitters"} {
			app.assert(t, sender, http.MethodGet, path, "", http.StatusNotFound, "not_found")
		}
	}
	if app.documentData(t) != before {
		t.Error("a request to a foreign document changed the data")
	}
}

// Every member sees the documents of colleagues and keys.
func TestDocuments_TeammateSees(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	owner, key := as(t, testutil.User1, org), app.asKey(t, org)
	template := app.newSignable(t, owner)
	app.assert(t, owner, http.MethodPost, "/v1/submissions/bulk", `{"template_id":"`+template+`","submitters":[{"name":"A"}]}`, http.StatusOK, "")
	var bulk string
	if err := app.pool.QueryRow(t.Context(), `SELECT id FROM submission`).Scan(&bulk); err != nil {
		t.Fatalf("read document: %v", err)
	}
	documents := map[string]string{
		"owner": app.newDocument(t, owner, template, 1).ID, "key": app.newDocument(t, key, template, 1).ID, "bulk": bulk,
	}

	for name, sender := range map[string]auth{"viewer": as(t, testutil.User2, org), "key": key} {
		list := app.send(t, sender, http.MethodGet, "/v1/signing-links", "")
		for author, id := range documents {
			if !strings.Contains(list.body, id) {
				t.Errorf("%s: list: %d %s, want the document of %s", name, list.status, list.body, author)
			}
			app.assert(t, sender, http.MethodGet, "/v1/signing-links/"+id, "", http.StatusOK, "")
			app.assert(t, sender, http.MethodGet, "/v1/submissions/"+id, "", http.StatusOK, "")
			// 409: found, but nobody has signed yet.
			app.assert(t, sender, http.MethodGet, "/v1/signing-links/"+id+"/document", "", http.StatusConflict, "validation_failed")
		}
	}
	if home := app.send(t, as(t, testutil.User1, ""), http.MethodGet, "/v1/signing-links", ""); !strings.Contains(home.body, `"items":[]`) {
		t.Errorf("the author at home: %s, want no documents of the organization", home.body)
	}
}

// The slug is all that a person needs to sign, so only those who may create documents get it.
func TestDocuments_ViewerGetsNoSigningLinks(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	owner := as(t, testutil.User1, org)
	doc := app.newDocument(t, owner, app.newSignable(t, owner), 1)
	signer := doc.Links[0]

	routes := []struct {
		path    string
		hasSlug bool // for those who may write documents
	}{
		{"/v1/signing-links", true},
		{"/v1/signing-links/" + doc.ID, true},
		{"/v1/submitters/" + signer.ID, true},
		{"/v1/submissions/" + doc.ID, false},
		{"/v1/events", false},
		{"/v1/stats", false},
	}
	assert := func(name string, sender auth, writer bool) {
		t.Helper()
		for _, r := range routes {
			got := app.send(t, sender, http.MethodGet, r.path, "")
			if got.status != http.StatusOK || strings.Contains(got.body, signer.Slug) != (writer && r.hasSlug) {
				t.Errorf("%s: GET %s: %d %s, want the slug = %t", name, r.path, got.status, got.body, writer && r.hasSlug)
			}
			if !writer {
				for _, field := range []string{`"slug"`, `"links"`, `"direct_url"`} {
					if strings.Contains(got.body, field) {
						t.Errorf("%s: GET %s has the field %s", name, r.path, field)
					}
				}
			}
		}
	}

	user := as(t, testutil.User2, org)
	assert("viewer", user, false)
	app.exec(t, `UPDATE organization_member SET role = 'member' WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID)
	assert("member", user, true)
	assert("key", app.asKey(t, org), true)
}

func TestDocuments_KeyGetsFinishedPDF(t *testing.T) {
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

	doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
	app.exec(t, `UPDATE submitter SET status = 'completed', completed_at = now()`)

	path := "/v1/signing-links/" + doc.ID + "/document"
	if got := app.send(t, app.asKey(t, testutil.AdminUser.AccountID), http.MethodGet, path, ""); got.status != http.StatusOK || !strings.HasPrefix(got.body, "%PDF") {
		t.Errorf("own key: %d %.200s, want a PDF", got.status, got.body)
	}
	app.assert(t, app.asKey(t, testutil.User1.AccountID), http.MethodGet, path, "", http.StatusNotFound, "not_found")
}

// Only the signer signs or declines, through the public link.
func TestSubmitters_OthersCannotSign(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.newDocument(t, admin, fixtureTemplate, 3)

	senders := map[string]auth{"member": admin, "key": app.asKey(t, testutil.AdminUser.AccountID)}
	before := app.documentData(t)
	for name, sender := range senders {
		for _, action := range []string{"complete", "decline"} {
			body := `{"submitter_id":"` + doc.Links[0].ID + `","reason":"no","fields":{"a":"b"}}`
			if got := app.send(t, sender, http.MethodPost, "/v1/submitters/"+action, body); got.status != http.StatusNotFound || got.Code != "not_found" {
				t.Errorf("%s: %s: %d %s, want 404", name, action, got.status, got.body)
			}
		}
	}
	if app.documentData(t) != before {
		t.Error("the signer was changed")
	}
}

type sentMail struct{}

func (sentMail) Type() models.NotificationType                    { return models.NotificationTypeEmail }
func (sentMail) Send(context.Context, *models.Notification) error { return nil }

// The handlers run with a mail provider that works: without one, resend can only fail.
func TestDocuments_ActionsStoreEvents(t *testing.T) {
	app := newAccessApp(t)
	doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)

	mail := notification.NewService()
	mail.RegisterProvider(sentMail{})
	repo := queries.NewSubmissionRepository(app.pool)
	service := submission.NewService(repo, mail, nil)
	actions := accessApp{App: fiber.New(), pool: app.pool}
	actions.Use(testutil.AuthMiddleware(testutil.AdminUser))
	api.NewSubmissionHandler(repo, service).RegisterRoutes(actions.Group("/submissions"))
	api.NewSubmitterHandler(repo, service).RegisterRoutes(actions.Group("/submitters"))

	document := `{"submission_id":"` + doc.ID + `"}`
	actions.assert(t, auth{}, http.MethodPost, "/submissions/send", document, http.StatusOK, "")
	actions.assert(t, auth{}, http.MethodPost, "/submitters/resend", `{"submitter_id":"`+doc.Links[1].ID+`"}`, http.StatusOK, "")
	actions.assert(t, auth{}, http.MethodPost, "/submissions/expire", document, http.StatusOK, "")

	want := []string{
		"submission.created submission " + doc.ID + " " + testutil.AdminUser.ID,
		"submission.expired submission " + doc.ID,
		"submitter.sent submitter " + doc.Links[0].ID, // the first signer: the order is sequential
		"submitter.sent submitter " + doc.Links[1].ID,
	}
	slices.Sort(want)
	if got := app.events(t); !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

func TestStats_OnlyOwnOrg(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	owner, key := as(t, testutil.User1, org), app.asKey(t, org)
	template := app.newSignable(t, owner)
	app.exec(t, `UPDATE template SET archived_at = now() WHERE id = $1`, app.newTemplate(t, owner))
	app.newDocument(t, owner, template, 1)
	signed := app.newDocument(t, key, template, 1)
	app.exec(t, `UPDATE submitter SET status = 'completed' WHERE submission_id = $1`, signed.ID)
	app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3) // of another organization

	assert := func(name string, sender auth, want map[string]int) {
		t.Helper()
		got := app.send(t, sender, http.MethodGet, "/v1/stats", "")
		stats := map[string]int{}
		if err := json.Unmarshal(got.Data, &stats); err != nil || got.status != http.StatusOK {
			t.Fatalf("%s: %d %s", name, got.status, got.body)
		}
		for key, count := range want {
			if stats[key] != count {
				t.Errorf("%s: %s = %d, want %d", name, key, stats[key], count)
			}
		}
	}
	own := map[string]int{
		"total_submissions": 2, "pending_submissions": 1, "in_progress_submissions": 0, "completed_submissions": 1,
		"total_templates": 2, "active_templates": 1, "total_submitters": 2,
	}
	assert("viewer", as(t, testutil.User2, org), own)
	assert("key", key, own)
	assert("author at home", as(t, testutil.User1, ""), map[string]int{"total_submissions": 0, "total_templates": 0, "total_submitters": 0})
}

func TestEvents_TeammateSees(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	owner, key := as(t, testutil.User1, org), app.asKey(t, org)
	template := app.newSignable(t, owner)
	first, second := app.newDocument(t, owner, template, 1), app.newDocument(t, key, template, 1)
	// A signer opens the link twice. The dashboard breaks on two events with one id.
	for range 2 {
		app.assert(t, auth{}, http.MethodPost, "/v1/public/sign/"+first.Links[0].Slug+"/open", "", http.StatusOK, "")
	}

	want := []string{"submission_created:" + first.ID, "submission_created:" + second.ID, "submitter_opened:" + first.Links[0].ID}
	slices.Sort(want)
	for name, sender := range map[string]auth{"viewer": as(t, testutil.User2, org), "key": key} {
		got := app.send(t, sender, http.MethodGet, "/v1/events", "")
		var list struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		if err := json.Unmarshal(got.Data, &list); err != nil || got.status != http.StatusOK {
			t.Fatalf("%s: %d %s", name, got.status, got.body)
		}
		ids := make([]string, len(list.Items))
		for i, item := range list.Items {
			ids[i] = item.ID
		}
		slices.Sort(ids)
		if !slices.Equal(ids, want) {
			t.Errorf("%s: events = %q, want %q", name, ids, want)
		}
	}
	if got := app.send(t, as(t, testutil.User2, ""), http.MethodGet, "/v1/events", ""); !strings.Contains(got.body, `"items":[]`) {
		t.Errorf("events at home: %s, want none", got.body)
	}
}

// A signer types the email of a user. The document stays without an author and in its organization.
func TestPublicSign_DoesNotReassignOwner(t *testing.T) {
	app := newAccessApp(t)
	org := testutil.User1.AccountID
	key := app.asKey(t, org)
	template := app.newSignable(t, key)

	for _, last := range []string{"complete", "decline"} {
		doc := app.newDocument(t, key, template, 1)
		path := "/v1/public/sign/" + doc.Links[0].Slug
		app.assert(t, auth{}, http.MethodPost, path+"/open", "", http.StatusOK, "")
		app.assert(t, auth{}, http.MethodPost, path+"/update", `{"name":"Signer","email":"`+testutil.User2.Email+`"}`, http.StatusOK, "")
		app.assert(t, auth{}, http.MethodPost, path+"/"+last, `{"fields":{"a":"b"},"reason":"no"}`, http.StatusOK, "")

		var kept bool
		err := app.pool.QueryRow(t.Context(), `
			SELECT d.created_by_user_id IS NULL AND d.organization_id = $2 AND s.email = $3
			FROM submission d JOIN submitter s ON s.submission_id = d.id WHERE d.id = $1
		`, doc.ID, org, testutil.User2.Email).Scan(&kept)
		if err != nil || !kept {
			t.Errorf("%s: without an author, in the organization, with the email = %t, %v", last, kept, err)
		}
	}
}

func TestBulkCreate_ForeignTemplate(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	archived := app.newSignable(t, user)
	app.exec(t, `UPDATE template SET archived_at = now() WHERE id = $1`, archived)
	before := app.documentData(t)

	for name, sender := range map[string]auth{"user": user, "key": app.asKey(t, testutil.User1.AccountID)} {
		for object, template := range map[string]string{
			"foreign": fixtureTemplate, "archived": archived, "missing": uuid.NewString(), "not an id": "abc",
		} {
			body := `{"template_id":"` + template + `","submitters":[{"name":"A"},{"name":"B"}]}`
			if got := app.send(t, sender, http.MethodPost, "/v1/submissions/bulk", body); got.status != http.StatusNotFound || got.Code != "not_found" {
				t.Errorf("%s, %s: %d %s, want 404", name, object, got.status, got.body)
			}
		}
	}
	if app.documentData(t) != before {
		t.Error("a refused request left rows")
	}
}

func TestBulkCreate_KeepsAuthor(t *testing.T) {
	for name, author := range map[string]string{"user": testutil.AdminUser.ID, "key": ""} {
		t.Run(name, func(t *testing.T) {
			app := newAccessApp(t)
			sender := as(t, testutil.AdminUser, "")
			if author == "" {
				sender = app.asKey(t, testutil.AdminUser.AccountID)
			}
			body := fmt.Sprintf(`{"template_id":%q,"submitters":[{"name":"A"},{"name":"B"}]}`, fixtureTemplate)
			app.assert(t, sender, http.MethodPost, "/v1/submissions/bulk", body, http.StatusOK, "")

			var documents int
			err := app.pool.QueryRow(t.Context(), `
				SELECT count(*) FROM submission d
				JOIN event e ON e.resource_id = d.id AND e.type = 'submission.created' AND e.actor_id IS NOT DISTINCT FROM d.created_by_user_id
				WHERE COALESCE(d.created_by_user_id::text, '') = $1 AND d.organization_id = $2
			`, author, testutil.AdminUser.AccountID).Scan(&documents)
			if err != nil || documents != 2 {
				t.Errorf("documents with the author and the event = %d, %v, want 2", documents, err)
			}
		})
	}
}
