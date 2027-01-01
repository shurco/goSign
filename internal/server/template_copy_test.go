package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/appdir"
)

// useFixtureFiles gives a test its own folder with the files of the pages of fixtureTemplate.
func useFixtureFiles(t *testing.T) {
	t.Helper()

	useDataDir(t)
	testutil.UseFixtureFiles(t, appdir.DataDir())
}

// assertFinishedFiles checks how many documents have a file of their own.
func (a accessApp) assertFinishedFiles(t *testing.T, want int) {
	t.Helper()

	var count int
	if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM file WHERE kind = 'signed'`).Scan(&count); err != nil || count != want {
		t.Errorf("%d finished files, %v, want %d", count, err, want)
	}
}

// fileCount is the number of stored files.
func (a accessApp) fileCount(t *testing.T) (count int) {
	t.Helper()

	if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM file`).Scan(&count); err != nil {
		t.Fatalf("count the files: %v", err)
	}
	return count
}

func (a accessApp) copyTemplate(t *testing.T, sender auth, id string) queries.StoredTemplate {
	t.Helper()

	got := a.send(t, sender, http.MethodPost, "/v1/templates/"+id+"/copy", `{"name":"Copy"}`)
	var template queries.StoredTemplate
	if err := json.Unmarshal(got.Data, &template); err != nil || got.status != http.StatusCreated {
		t.Fatalf("copy template: %d %s", got.status, got.body)
	}
	return template
}

// templateRow is the stored template without what must differ in a copy.
func (a accessApp) templateRow(t *testing.T, id string) string {
	t.Helper()

	var row string
	err := a.pool.QueryRow(t.Context(), `
		SELECT (to_jsonb(t) - ARRAY['id', 'slug', 'name', 'created_at', 'updated_at'])::text
		FROM template t WHERE id = $1
	`, id).Scan(&row)
	if err != nil {
		t.Fatalf("read template: %v", err)
	}
	return row
}

// Both templates show the same pages, and a change of one form does not change the other.
func TestCloneTemplate_SharedPages(t *testing.T) {
	useFixtureFiles(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	// Everything that a template can have.
	app.exec(t, `
		UPDATE template SET folder_id = $2, category = 'legal', tags = '{rent,home}', settings = '{"expiration_days": 7}',
			default_locale = 'de', translations = '{"de": {"name": "Miete"}}', field_conditions = '{"a": 1}'
		WHERE id = $1
	`, fixtureTemplate, fixtureFolder)
	app.assert(t, admin, http.MethodPost, "/v1/templates/favorites", `{"template_id":"`+fixtureTemplate+`"}`, http.StatusCreated, "")
	original := app.template(t, admin, fixtureTemplate)
	row, files := app.templateRow(t, fixtureTemplate), app.fileCount(t)

	copied := app.copyTemplate(t, admin, fixtureTemplate)

	if copied.ID == original.ID || copied.Slug == original.Slug || copied.Name != "Copy" {
		t.Errorf("copy = %s %s %q, want a new id, slug and name", copied.ID, copied.Slug, copied.Name)
	}
	if len(copied.Documents) != 3 || !reflect.DeepEqual(copied.Content.Pages, original.Content.Pages) || !reflect.DeepEqual(copied.Content.Roles, original.Content.Roles) {
		t.Fatalf("copy = %+v, want the same 3 pages with previews and the same signers", copied)
	}
	if got := app.templateRow(t, copied.ID); got != row {
		t.Errorf("copy:\n%s\nwant\n%s", got, row)
	}
	if got := app.fileCount(t); got != files {
		t.Errorf("%d files, want the %d of before: pages are shared", got, files)
	}
	if list := app.templates(t, admin, "favorites=true"); len(list.Items) != 1 || list.Items[0].ID != fixtureTemplate {
		t.Errorf("favorites = %+v, want only the original", list)
	}

	// Whatever happens to the copy, the original stays.
	app.save(t, admin, copied.ID, copied.Content.Pages[1].FileID)
	app.assert(t, admin, http.MethodDelete, "/v1/templates/"+copied.ID, "", http.StatusOK, "")
	after := app.template(t, admin, fixtureTemplate)
	if app.templateRow(t, fixtureTemplate) != row || len(after.Documents) != 3 {
		t.Errorf("a change of the copy has changed the original: %+v", after)
	}
}

// The copy waits for a delete that is running, and then finds nothing.
func TestCloneTemplate_DeletedMeanwhile(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	release := app.holdUntilWaiting(t, `UPDATE template SET archived_at = now() WHERE id = $1`, fixtureTemplate)

	var wg sync.WaitGroup
	wg.Go(func() {
		app.assert(t, admin, http.MethodPost, "/v1/templates/"+fixtureTemplate+"/copy", `{"name":"Copy"}`, http.StatusNotFound, "not_found")
	})
	release(1)
	wg.Wait()

	if list := app.templates(t, admin, ""); len(list.Items) != 0 {
		t.Errorf("templates = %+v, want no copy", list)
	}
}

// Whatever comes first, there is a full copy or none.
func TestCloneTemplate_AtOnceWithDelete(t *testing.T) {
	useFixtureFiles(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	files := app.fileCount(t)

	const copies = 8
	answers := make([]answer, copies)
	var wg sync.WaitGroup
	for i := range copies {
		wg.Go(func() {
			answers[i] = app.send(t, admin, http.MethodPost, "/v1/templates/"+fixtureTemplate+"/copy", `{"name":"Copy"}`)
		})
	}
	wg.Go(func() {
		app.assert(t, admin, http.MethodDelete, "/v1/templates/"+fixtureTemplate, "", http.StatusOK, "")
	})
	wg.Wait()

	for _, got := range answers {
		switch got.status {
		case http.StatusCreated:
			var copied queries.StoredTemplate
			if err := json.Unmarshal(got.Data, &copied); err != nil || len(copied.Content.Pages) != 3 || len(copied.Documents) != 3 {
				t.Errorf("half a copy: %s", got.body)
			}
		case http.StatusNotFound:
		default:
			t.Errorf("copy: %d %s, want 201 or 404", got.status, got.body)
		}
	}
	if got := app.fileCount(t); got != files {
		t.Errorf("%d files, want the %d of before", got, files)
	}
}

// A template without pages.
func TestCloneTemplate_NoPages(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")

	copied := app.copyTemplate(t, user, app.newTemplate(t, user))
	if copied.Documents == nil || copied.Content.Pages == nil || copied.Content.Fields == nil || copied.Content.Roles == nil {
		t.Errorf("copy = %+v, want empty lists like in the original", copied)
	}
	app.copyTemplate(t, user, copied.ID)
}

func TestCloneTemplate_Refused(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	id := app.newTemplate(t, as(t, testutil.User1, org))
	path := "/v1/templates/" + id

	viewer := as(t, testutil.User2, org)
	app.assert(t, viewer, http.MethodPost, path+"/copy", `{"name":"Copy"}`, http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodDelete, path, "", http.StatusForbidden, "forbidden")
	for _, body := range []string{"", `{}`, `{"name":""}`, `{"name":"` + strings.Repeat("я", 256) + `"}`} {
		app.assert(t, as(t, testutil.User1, org), http.MethodPost, path+"/copy", body, http.StatusBadRequest, "validation_failed")
	}
}

func TestDeleteTemplate_DocumentStillOpens(t *testing.T) {
	useFixtureFiles(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.newDocument(t, admin, fixtureTemplate, 3)
	path := "/v1/templates/" + fixtureTemplate
	files := app.fileCount(t)
	before := app.send(t, auth{}, http.MethodGet, "/v1/sign/"+doc.Links[0].Slug, "")

	app.assert(t, admin, http.MethodDelete, path, "", http.StatusOK, "")

	for _, action := range []string{"open", "complete"} {
		if got := app.sign(t, doc.Links[0].Slug, action); got.status != http.StatusOK {
			t.Errorf("%s: %d %s", action, got.status, got.body)
		}
	}
	after := app.send(t, auth{}, http.MethodGet, "/v1/sign/"+doc.Links[1].Slug, "")
	for _, page := range []string{"Example Template", fixtureAttachment, "Second signer"} {
		if after.status != http.StatusOK || !strings.Contains(before.body, page) || !strings.Contains(after.body, page) {
			t.Errorf("signer: %d %s, want %q as before", after.status, after.body, page)
		}
	}
	if got := app.send(t, admin, http.MethodGet, "/v1/documents", ""); !strings.Contains(got.body, doc.ID) || !strings.Contains(got.body, "Example Template") {
		t.Errorf("documents: %d %s, want the sent one", got.status, got.body)
	}
	if got := app.fileCount(t); got != files {
		t.Errorf("%d files, want all %d", got, files)
	}

	if list := app.templates(t, admin, ""); len(list.Items) != 0 {
		t.Errorf("templates = %+v, want none", list)
	}
	app.assert(t, admin, http.MethodDelete, path, "", http.StatusNotFound, "not_found")
	app.assert(t, admin, http.MethodPost, path+"/copy", `{"name":"Copy"}`, http.StatusNotFound, "not_found")
	app.assert(t, admin, http.MethodPost, "/v1/documents", `{"template_id":"`+fixtureTemplate+`","send":true,"signers":[`+linkSigner("first", "")+`]}`, http.StatusNotFound, "not_found")
}
