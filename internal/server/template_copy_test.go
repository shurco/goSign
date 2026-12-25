package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/appdir"
)

// useFixturePages gives a test its own folder with the pages of fixtureTemplate.
func useFixturePages(t *testing.T) {
	t.Helper()

	useDataDir(t)
	if err := os.CopyFS(appdir.LcPages(), os.DirFS("../../fixtures/pages")); err != nil {
		t.Fatalf("copy pages: %v", err)
	}
}

// pageFiles returns the content of every file with pages, by its path.
func pageFiles(t *testing.T) map[string]string {
	t.Helper()

	files := map[string]string{}
	err := filepath.WalkDir(appdir.LcPages(), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		files[path] = entry.Type().String()
		if entry.Type().IsRegular() {
			data, err := os.ReadFile(path)
			files[path] = string(data)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read pages: %v", err)
	}
	return files
}

func (a accessApp) copyTemplate(t *testing.T, sender auth, id string) models.Template {
	t.Helper()

	got := a.send(t, sender, http.MethodPost, "/v1/templates/"+id+"/copy", `{"name":"Copy"}`)
	var template models.Template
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
		SELECT (to_jsonb(t) - ARRAY['id', 'slug', 'name', 'created_at', 'updated_at', 'submitters'])::text
		FROM template t WHERE id = $1
	`, id).Scan(&row)
	if err != nil {
		t.Fatalf("read template: %v", err)
	}
	return row
}

func TestCloneTemplate_IndependentPages(t *testing.T) {
	useFixturePages(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	// Everything that a template can have. The last field lies on a page that was removed.
	removed := uuid.NewString()
	app.exec(t, `
		UPDATE template SET folder_id = $2, category = 'legal', tags = '{rent,home}', settings = '{"expiration_days": 7}',
			default_locale = 'de', translations = '{"de": {"name": "Miete"}}', field_conditions = '{"a": 1}',
			fields = fields || jsonb_build_array(jsonb_build_object('id', 'f9', 'submitter_id', 's', 'name', 'Removed', 'type', 'text', 'required', false,
				'default_value', 'x', 'condition_groups', jsonb_build_array(jsonb_build_object('logic', 'AND', 'action', 'show', 'conditions', '[]'::jsonb)),
				'areas', jsonb_build_array(jsonb_build_object('attachment_id', $3::text, 'page', 0, 'x', 0.1, 'y', 0.1, 'w', 0.1, 'h', 0.1))))
		WHERE id = $1
	`, fixtureTemplate, fixtureFolder, removed)
	app.assert(t, admin, http.MethodPost, "/v1/templates/favorites", `{"template_id":"`+fixtureTemplate+`"}`, http.StatusCreated, "")
	// The server writes fields and pages in its own form; the copy is compared with this form.
	original := app.template(t, admin, fixtureTemplate)
	body, _ := json.Marshal(map[string]any{"schema": original.Schema, "fields": original.Fields})
	app.assert(t, admin, http.MethodPut, "/v1/templates/"+fixtureTemplate, string(body), http.StatusOK, "")
	original = app.template(t, admin, fixtureTemplate)
	row, files := app.templateRow(t, fixtureTemplate), pageFiles(t)

	copied := app.copyTemplate(t, admin, fixtureTemplate)

	if copied.ID == original.ID || copied.Slug == original.Slug || copied.Name != "Copy" {
		t.Errorf("copy = %s %s %q, want a new id, slug and name", copied.ID, copied.Slug, copied.Name)
	}
	if len(copied.Schema) != 3 || len(copied.Documents) != 3 || !reflect.DeepEqual(copied.Submitters, original.Submitters) {
		t.Fatalf("copy = %+v, want 3 pages with previews and the same signers", copied)
	}
	copiedRow := app.templateRow(t, copied.ID)
	if strings.Contains(copiedRow, removed) {
		t.Error("the copy still has the id of the removed page")
	}
	copiedRow = strings.ReplaceAll(copiedRow, copied.Fields[4].Areas[0].AttachmentID, removed)
	copiedFiles := pageFiles(t)
	for i, page := range original.Schema {
		own := copied.Schema[i].AttachmentID
		if strings.Contains(copiedRow, page.AttachmentID) {
			t.Errorf("page %d: the copy still has the id of the original", i)
		}
		copiedRow = strings.ReplaceAll(copiedRow, own, page.AttachmentID)
		for path, content := range files {
			if strings.Contains(path, page.AttachmentID) && copiedFiles[strings.ReplaceAll(path, page.AttachmentID, own)] != content {
				t.Errorf("page %d: %s is not the same in the copy", i, path)
			}
		}
	}
	if copiedRow != row {
		t.Errorf("copy:\n%s\nwant\n%s", copiedRow, row)
	}
	if len(copiedFiles) != 2*len(files)-1 { // without lc_pages itself
		t.Errorf("%d files, want twice %d", len(copiedFiles), len(files)-1)
	}
	if list := app.templates(t, admin, "favorites=true"); list.Total != 1 || list.Items[0].ID != fixtureTemplate {
		t.Errorf("favorites = %+v, want only the original", list)
	}

	// Whatever happens to the copy, the original stays.
	app.assert(t, admin, http.MethodPut, "/v1/templates/"+copied.ID, schemaBody(copied.Schema[1].AttachmentID), http.StatusOK, "")
	app.exec(t, `DELETE FROM storage_attachment WHERE record_id = $1`, copied.ID)
	app.exec(t, `DELETE FROM storage_blob b WHERE NOT EXISTS (SELECT 1 FROM storage_attachment WHERE blob_id = b.id)`)
	app.assert(t, admin, http.MethodDelete, "/v1/templates/"+copied.ID, "", http.StatusOK, "")
	after := app.template(t, admin, fixtureTemplate)
	if app.templateRow(t, fixtureTemplate) != row || len(after.Documents) != 3 || len(after.Documents[0].PreviewImages) != 1 {
		t.Errorf("a change of the copy has changed the original: %+v", after)
	}
}

// A page without a picture has no row in storage_attachment. The same page can be there twice.
func TestCloneTemplate_NoPreview(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	key := app.asKey(t, testutil.User1.OrganizationID) // a key copies as well
	id, page := app.newTemplate(t, key), uuid.NewString()
	app.exec(t, `
		UPDATE template SET schema = jsonb_build_array(jsonb_build_object('attachment_id', $2::text, 'name', 'one'),
			jsonb_build_object('attachment_id', $2::text, 'name', 'two')) WHERE id = $1
	`, id, page)
	dir := filepath.Join(appdir.LcPages(), page)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0.pdf"), []byte("page"), 0o644); err != nil {
		t.Fatal(err)
	}

	copied := app.copyTemplate(t, key, id)

	if len(copied.Schema) != 2 || copied.Schema[0].AttachmentID != copied.Schema[1].AttachmentID || copied.Schema[0].AttachmentID == page {
		t.Fatalf("schema = %+v, want the page twice with a new id", copied.Schema)
	}
	data, err := os.ReadFile(filepath.Join(appdir.LcPages(), copied.Schema[0].AttachmentID, "0.pdf"))
	if err != nil || string(data) != "page" {
		t.Errorf("page = %q, %v", data, err)
	}
}

func TestCloneTemplate_FileErrorLeavesNothing(t *testing.T) {
	page := func(id string) string { return filepath.Join(appdir.LcPages(), id) }
	const last = "82255e6c-36f2-4518-b5e6-ed398180842f" // the pages before it can be copied

	for name, spoil := range map[string]func(t *testing.T, app accessApp) error{
		"no folder": func(*testing.T, accessApp) error { return os.RemoveAll(page(last)) },
		"a link to a file": func(*testing.T, accessApp) error {
			return os.Symlink(filepath.Join(page(fixtureAttachment), "0.pdf"), filepath.Join(page(last), "1.pdf"))
		},
		"a relative link inside the folder": func(*testing.T, accessApp) error {
			return os.Symlink("0.pdf", filepath.Join(page(last), "1.pdf"))
		},
		"a link instead of the folder": func(*testing.T, accessApp) error {
			if err := os.RemoveAll(page(last)); err != nil {
				return err
			}
			return os.Symlink(fixtureAttachment, page(last))
		},
		"a path instead of an id": func(t *testing.T, app accessApp) error {
			app.exec(t, `UPDATE template SET schema = replace(schema::text, $2, $3)::jsonb WHERE id = $1`, fixtureTemplate, last, "../lc_pages/"+last)
			return nil
		},
		"a folder of a page instead of an id": func(t *testing.T, app accessApp) error {
			app.exec(t, `UPDATE template SET schema = replace(schema::text, $2, $3)::jsonb WHERE id = $1`, fixtureTemplate, last, last+"/p")
			return nil
		},
		"an empty id": func(t *testing.T, app accessApp) error {
			app.exec(t, `UPDATE template SET schema = replace(schema::text, $2, '')::jsonb WHERE id = $1`, fixtureTemplate, last)
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			useFixturePages(t)
			app := newAccessApp(t)
			if err := spoil(t, app); err != nil {
				t.Fatalf("spoil: %v", err)
			}
			data, files := app.templateData(t), len(pageFiles(t))

			app.assert(t, as(t, testutil.AdminUser, ""), http.MethodPost, "/v1/templates/"+fixtureTemplate+"/copy", `{"name":"Copy"}`, http.StatusInternalServerError, "internal")
			if app.templateData(t) != data {
				t.Error("the copy left rows")
			}
			if got := len(pageFiles(t)); got != files {
				t.Errorf("%d files, want %d as before", got, files)
			}
		})
	}
}

// The template is deleted when its files are copied already: the lock stops the copy there.
func TestCloneTemplate_DeletedMeanwhile(t *testing.T) {
	useFixturePages(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	files := len(pageFiles(t))
	release := app.holdUntilWaiting(t, `LOCK TABLE storage_blob IN EXCLUSIVE MODE`) // reading goes on

	var wg sync.WaitGroup
	wg.Go(func() {
		app.assert(t, admin, http.MethodPost, "/v1/templates/"+fixtureTemplate+"/copy", `{"name":"Copy"}`, http.StatusNotFound, "not_found")
	})
	deadline := time.Now().Add(10 * time.Second)
	for len(pageFiles(t)) < 2*files-1 && time.Now().Before(deadline) { // the folder lc_pages counts once
		time.Sleep(10 * time.Millisecond)
	}
	app.assert(t, admin, http.MethodDelete, "/v1/templates/"+fixtureTemplate, "", http.StatusOK, "")
	release(1)
	wg.Wait()

	if got := len(pageFiles(t)); got != files {
		t.Errorf("%d files, want only the %d of the original", got, files)
	}
}

// Whatever comes first, there is a full copy or none, and the files of the original stay.
func TestCloneTemplate_AtOnceWithDelete(t *testing.T) {
	useFixturePages(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	files := len(pageFiles(t)) - 1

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

	made := 0
	for _, got := range answers {
		switch got.status {
		case http.StatusCreated:
			made++
			var copied models.Template
			if err := json.Unmarshal(got.Data, &copied); err != nil || len(copied.Schema) != 3 || len(copied.Documents) != 3 {
				t.Errorf("half a copy: %s", got.body)
			}
		case http.StatusNotFound:
		default:
			t.Errorf("copy: %d %s, want 201 or 404", got.status, got.body)
		}
	}
	if got := len(pageFiles(t)) - 1; got != (made+1)*files {
		t.Errorf("%d files, want those of %d copies and the original", got, made)
	}
}

// There is not even a folder for pages yet.
func TestCloneTemplate_NoPages(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")

	copied := app.copyTemplate(t, user, app.newTemplate(t, user))
	if copied.Schema == nil || copied.Fields == nil || copied.Submitters == nil {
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
	useFixturePages(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.newDocument(t, admin, fixtureTemplate, 3)
	path := "/v1/templates/" + fixtureTemplate
	files := len(pageFiles(t))
	before := app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+doc.Links[0].Slug, "")

	app.assert(t, admin, http.MethodDelete, path, "", http.StatusOK, "")

	for _, action := range []string{"open", "complete"} {
		if got := app.sign(t, doc.Links[0].Slug, action); got.status != http.StatusOK {
			t.Errorf("%s: %d %s", action, got.status, got.body)
		}
	}
	after := app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+doc.Links[1].Slug, "")
	for _, page := range []string{"Example Template", fixtureAttachment, "Second signer"} {
		if after.status != http.StatusOK || !strings.Contains(before.body, page) || !strings.Contains(after.body, page) {
			t.Errorf("signer: %d %s, want %q as before", after.status, after.body, page)
		}
	}
	if got := app.send(t, admin, http.MethodGet, "/v1/signing-links", ""); !strings.Contains(got.body, doc.ID) || !strings.Contains(got.body, "Example Template") {
		t.Errorf("documents: %d %s, want the sent one", got.status, got.body)
	}
	if got := len(pageFiles(t)); got != files {
		t.Errorf("%d files, want all %d", got, files)
	}

	if list := app.templates(t, admin, ""); list.Total != 0 {
		t.Errorf("templates = %+v, want none", list)
	}
	app.assert(t, admin, http.MethodDelete, path, "", http.StatusNotFound, "not_found")
	app.assert(t, admin, http.MethodPost, path+"/copy", `{"name":"Copy"}`, http.StatusNotFound, "not_found")
	app.assert(t, admin, http.MethodPost, "/v1/signing-links", `{"template_id":"`+fixtureTemplate+`","submitters":[{},{},{}]}`, http.StatusNotFound, "not_found")
}
