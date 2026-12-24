package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/appdir"
)

const (
	fixtureFolder     = "765761bc-e27c-49de-9f4f-c8463bee2eb6" // of the administrator
	fixtureAttachment = "5a18b85d-e581-462c-903d-8ed00432fd39" // the first page of fixtureTemplate
	user1Folder       = "263eca4f-47c4-4504-a3a5-0fa4c788f14d"
)

// useDataDir keeps the pages that a test uploads in a temporary folder. Call it before newAccessApp.
func useDataDir(t *testing.T) {
	t.Helper()

	t.Setenv("GOSIGN_DATA_DIR", t.TempDir())
	appdir.Init()
}

// pdfBody is a request that adds the pages of a PDF to a template.
func pdfBody(t *testing.T) string {
	t.Helper()

	file, err := os.ReadFile("../../fixtures/testfiles/testfile12.pdf")
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	return `{"type":"pdf","append":true,"file_base64":"` + base64.StdEncoding.EncodeToString(file) + `"}`
}

func (a accessApp) newTemplate(t *testing.T, sender auth) string {
	t.Helper()

	return a.create(t, sender, "/v1/templates/empty")
}

func (a accessApp) newFolder(t *testing.T, sender auth) string {
	t.Helper()

	return a.create(t, sender, "/v1/templates/folders")
}

func (a accessApp) create(t *testing.T, sender auth, path string) string {
	t.Helper()

	got := a.send(t, sender, http.MethodPost, path, `{"name":"Mine"}`)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
		t.Fatalf("POST %s: %d %s", path, got.status, got.body)
	}
	return created.ID
}

func (a accessApp) template(t *testing.T, sender auth, id string) models.Template {
	t.Helper()

	got := a.send(t, sender, http.MethodGet, "/v1/templates/"+id, "")
	var template models.Template
	if err := json.Unmarshal(got.Data, &template); err != nil || got.status != http.StatusOK {
		t.Fatalf("get template: %d %s", got.status, got.body)
	}
	return template
}

// templateData is everything the server stores about templates, to see that nothing changed.
func (a accessApp) templateData(t *testing.T) string {
	t.Helper()

	var data string
	err := a.pool.QueryRow(t.Context(), `
		SELECT concat_ws(E'\n',
			(SELECT string_agg(t::text, E'\n' ORDER BY id) FROM template t),
			(SELECT string_agg(f::text, E'\n' ORDER BY id) FROM template_folder f),
			(SELECT string_agg(f::text, E'\n' ORDER BY id) FROM template_favorite f),
			(SELECT string_agg(s::text, E'\n' ORDER BY id) FROM storage_attachment s),
			(SELECT string_agg(b::text, E'\n' ORDER BY id) FROM storage_blob b))
	`).Scan(&data)
	if err != nil {
		t.Fatalf("read templates: %v", err)
	}
	return data
}

// A foreign object answers like a missing one, and nothing changes.
func TestTemplates_ForeignOrg(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	pdf := pdfBody(t)
	user := as(t, testutil.User1, "")
	own := app.newTemplate(t, user)
	// A favorite that was made before the server checked the organization.
	app.exec(t, `INSERT INTO template_favorite (template_id, user_id) VALUES ($1, $2)`, fixtureTemplate, testutil.User1.ID)

	type request struct{ method, path, body string }
	requests := func(template, folder string) []request {
		path := "/v1/templates/" + template
		return []request{
			{http.MethodGet, path, ""},
			{http.MethodPut, path, `{"name":"Stolen"}`},
			{http.MethodPut, path, `{"schema":[]}`},
			{http.MethodPost, path + "/from-file", pdf},
			{http.MethodPost, path + "/conditions/validate", `{"fields":[]}`},
			{http.MethodPut, path + "/move", `{"folder_id":""}`},
			{http.MethodPut, path + "/move", `{"folder_id":"` + user1Folder + `"}`},
			{http.MethodPut, "/v1/templates/" + own + "/move", `{"folder_id":"` + folder + `"}`},
			{http.MethodPut, "/v1/templates/folders/" + folder, `{"name":"Stolen"}`},
			{http.MethodDelete, "/v1/templates/folders/" + folder, ""},
		}
	}
	favorites := func(template string) []request {
		return []request{
			{http.MethodPost, "/v1/templates/favorites", `{"template_id":"` + template + `"}`},
			{http.MethodDelete, "/v1/templates/favorites/" + template, ""},
		}
	}

	senders := map[string]auth{"user": user, "key": app.asKey(t, testutil.User1.AccountID)}
	before := app.templateData(t)
	for name, sender := range senders {
		for object, ids := range map[string][2]string{
			"foreign": {fixtureTemplate, fixtureFolder}, "missing": {uuid.NewString(), uuid.NewString()}, "not an id": {"abc", "abc"},
		} {
			list := requests(ids[0], ids[1])
			if name == "user" { // a key has no favorites
				list = append(list, favorites(ids[0])...)
			}
			for _, r := range list {
				if got := app.send(t, sender, r.method, r.path, r.body); got.status != http.StatusNotFound || got.Code != "not_found" {
					t.Errorf("%s, %s: %s %s: %d %s, want 404", name, object, r.method, r.path, got.status, got.body)
				}
			}
		}
	}
	if app.templateData(t) != before {
		t.Error("a request to a foreign object changed the data")
	}

	for _, path := range []string{"/v1/templates", "/v1/templates/search", "/v1/templates/search?favorites=true", "/v1/templates/favorites", "/v1/templates/folders"} {
		got := app.send(t, user, http.MethodGet, path, "")
		if got.status != http.StatusOK || strings.Contains(got.body, fixtureTemplate) || strings.Contains(got.body, fixtureFolder) {
			t.Errorf("GET %s: %d %s, want no foreign objects", path, got.status, got.body)
		}
	}
}

func TestTemplates_List(t *testing.T) {
	app := newAccessApp(t)
	key := app.asKey(t, testutil.User1.AccountID)
	want := app.newTemplate(t, key)
	app.newTemplate(t, as(t, testutil.User2, ""))

	for _, path := range []string{"/v1/templates", "/v1/templates?page_size=0", "/v1/templates?query=min"} {
		got := app.send(t, key, http.MethodGet, path, "")
		var list struct {
			Items []models.Template `json:"items"`
			Total int               `json:"total"`
		}
		if err := json.Unmarshal(got.Data, &list); err != nil || list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != want {
			t.Errorf("GET %s: %d %s, want only %s", path, got.status, got.body, want)
		}
	}
}

func TestTemplates_Favorites(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	template := app.newTemplate(t, as(t, testutil.User1, org))
	other := app.newTemplate(t, as(t, testutil.User1, org))
	viewer := as(t, testutil.User2, org)

	add := `{"template_id":"` + template + `"}`
	app.assert(t, viewer, http.MethodPost, "/v1/templates/favorites", add, http.StatusCreated, "")
	app.assert(t, viewer, http.MethodPost, "/v1/templates/favorites", add, http.StatusCreated, "") // a double click

	for _, path := range []string{"/v1/templates/favorites", "/v1/templates/search?favorites=true"} {
		got := app.send(t, viewer, http.MethodGet, path, "")
		if got.status != http.StatusOK || !strings.Contains(got.body, template) || strings.Contains(got.body, other) {
			t.Errorf("GET %s: %d %s, want only %s", path, got.status, got.body, template)
		}
	}
	// Favorites of the same person in another organization are not mixed in.
	if got := app.send(t, as(t, testutil.User2, ""), http.MethodGet, "/v1/templates/favorites", ""); strings.Contains(got.body, template) {
		t.Errorf("favorites at home: %s", got.body)
	}

	app.assert(t, viewer, http.MethodDelete, "/v1/templates/favorites/"+template, "", http.StatusOK, "")
	app.assert(t, viewer, http.MethodDelete, "/v1/templates/favorites/"+template, "", http.StatusOK, "")
	if got := app.send(t, viewer, http.MethodGet, "/v1/templates/favorites", ""); strings.Contains(got.body, template) {
		t.Errorf("favorites after the removal: %s", got.body)
	}
}

func TestAPIKey_FavoritesSearch(t *testing.T) {
	app := newAccessApp(t)
	key := app.asKey(t, testutil.AdminUser.AccountID)

	app.assert(t, key, http.MethodGet, "/v1/templates/search?favorites=true", "", http.StatusBadRequest, "validation_failed")
	app.assert(t, key, http.MethodGet, "/v1/templates/search?favorites=false", "", http.StatusOK, "")
}

// Folders follow the organization of the token, not the personal one of the user.
func TestFolders_SwitchedOrganization(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)

	for name, sender := range map[string]auth{"member": as(t, testutil.User2, org), "key": app.asKey(t, org)} {
		template, folder := app.newTemplate(t, sender), app.newFolder(t, sender)

		if got := app.send(t, sender, http.MethodGet, "/v1/templates/folders", ""); !strings.Contains(got.body, folder) {
			t.Errorf("%s: folders: %d %s, want %s", name, got.status, got.body, folder)
		}
		app.assert(t, sender, http.MethodPut, "/v1/templates/folders/"+folder, `{"name":"Renamed"}`, http.StatusOK, "")
		for _, target := range []string{folder, ""} {
			app.assert(t, sender, http.MethodPut, "/v1/templates/"+template+"/move", `{"folder_id":"`+target+`"}`, http.StatusOK, "")
			if got := app.template(t, sender, template).FolderID; got != target {
				t.Errorf("%s: folder = %q, want %q", name, got, target)
			}
		}
		if got := app.send(t, as(t, testutil.User2, ""), http.MethodGet, "/v1/templates/folders", ""); strings.Contains(got.body, folder) {
			t.Errorf("%s: the folder is in the personal organization: %s", name, got.body)
		}
	}
}

func TestDeleteFolder_WithTemplates(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	template := app.newTemplate(t, user)
	app.assert(t, user, http.MethodPut, "/v1/templates/"+template+"/move", `{"folder_id":"`+user1Folder+`"}`, http.StatusOK, "")

	app.assert(t, user, http.MethodDelete, "/v1/templates/folders/"+user1Folder, "", http.StatusOK, "")
	if got := app.template(t, user, template).FolderID; got != "" {
		t.Errorf("folder = %q, want the root", got)
	}
	app.assert(t, user, http.MethodDelete, "/v1/templates/folders/"+user1Folder, "", http.StatusNotFound, "not_found")
}

func schemaBody(ids ...string) string {
	schema := make([]models.Schema, len(ids))
	for i, id := range ids {
		schema[i] = models.Schema{AttachmentID: id, Name: fmt.Sprintf("page_%d", i+1)}
	}
	body, _ := json.Marshal(map[string]any{"name": "Saved", "schema": schema})
	return string(body)
}

// The finished PDF is made of the pages in the schema, so a foreign page there is a leak.
func TestUpdateTemplate_ForeignAttachment(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	path := "/v1/templates/" + id

	// One page is only in the schema: it was saved without a picture. The other one is only in the
	// storage: the editor has removed it, and "undo" puts it back.
	inSchema, stored := uuid.NewString(), uuid.NewString()
	app.exec(t, `UPDATE template SET schema = jsonb_build_array(jsonb_build_object('attachment_id', $2::text, 'name', 'page_1')) WHERE id = $1`, id, inSchema)
	app.exec(t, `
		INSERT INTO storage_attachment (id, blob_id, record_type, record_id, name, service_name)
		SELECT $1, blob_id, 'Template', $2, 'documents', 'disk' FROM storage_attachment WHERE id = $3
	`, stored, id, fixtureAttachment)

	for name, ids := range map[string][]string{
		"foreign": {fixtureAttachment}, "own and foreign": {inSchema, fixtureAttachment}, "unknown": {uuid.NewString()}, "empty": {""},
	} {
		if got := app.send(t, user, http.MethodPut, path, schemaBody(ids...)); got.status != http.StatusBadRequest || got.Code != "validation_failed" {
			t.Errorf("%s: %d %s, want 400", name, got.status, got.body)
		}
	}
	if got := app.template(t, user, id); got.Name != "Mine" || len(got.Schema) != 1 || got.Schema[0].AttachmentID != inSchema {
		t.Errorf("a refused request changed the template: %s, %+v", got.Name, got.Schema)
	}

	app.assert(t, user, http.MethodPut, path, schemaBody(stored, inSchema), http.StatusOK, "")
	app.assert(t, user, http.MethodPut, path, schemaBody(inSchema), http.StatusOK, "")
	app.assert(t, user, http.MethodPut, path, schemaBody(stored), http.StatusOK, "")
	app.assert(t, user, http.MethodPut, path, `{"schema":null}`, http.StatusOK, "")
	if got := app.template(t, user, id); got.Name != "Saved" || len(got.Schema) != 0 {
		t.Errorf("template = %s, %+v, want it saved without pages", got.Name, got.Schema)
	}
}

func TestUpdateTemplate_PathInAttachment(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for _, id := range []string{"../" + fixtureAttachment, fixtureAttachment + "/../" + uuid.NewString(), fixtureAttachment + "/", "..", "/etc"} {
		app.assert(t, admin, http.MethodPut, "/v1/templates/"+fixtureTemplate, schemaBody(id), http.StatusBadRequest, "validation_failed")
	}
}

// The editor adds pages and saves the schema that it got back.
func TestAttachFile_SaveSchema(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	member := as(t, testutil.User2, org)
	id := app.newTemplate(t, member)
	pdf := pdfBody(t)

	for range 2 {
		app.assert(t, member, http.MethodPost, "/v1/templates/"+id+"/from-file", pdf, http.StatusOK, "")
	}
	template := app.template(t, member, id)
	if len(template.Schema) < 2 {
		t.Fatalf("schema = %+v, want the pages of both files", template.Schema)
	}
	ids := make([]string, len(template.Schema))
	for i, page := range template.Schema {
		ids[i] = page.AttachmentID
		if _, err := os.Stat(appdir.LcPages() + "/" + page.AttachmentID + "/0.pdf"); err != nil {
			t.Errorf("page %d: %v", i, err)
		}
	}
	app.assert(t, member, http.MethodPut, "/v1/templates/"+id, schemaBody(ids...), http.StatusOK, "")
}

// Old documents can belong to another organization than their template, which may be archived.
func TestPublicSign_ForeignTemplate(t *testing.T) {
	app := newAccessApp(t)
	document, slug := uuid.NewString(), uuid.NewString()
	app.exec(t, `
		INSERT INTO submission (id, template_id, organization_id, slug, source, submitters_order)
		VALUES ($1, $2, $3, gen_random_uuid(), 'api', '0')
	`, document, fixtureTemplate, testutil.User1.AccountID)
	app.exec(t, `INSERT INTO submitter (submission_id, name, slug) VALUES ($1, 'Signer', $2)`, document, slug)
	app.exec(t, `UPDATE template SET archived_at = now() WHERE id = $1`, fixtureTemplate)

	got := app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+slug, "")
	if got.status != http.StatusOK || !strings.Contains(got.body, "Example Template") || !strings.Contains(got.body, fixtureAttachment) {
		t.Errorf("signer: %d %s, want the document", got.status, got.body)
	}
}

func TestTemplates_Archived(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	app.exec(t, `UPDATE template SET archived_at = now() WHERE id = $1`, id)

	path := "/v1/templates/" + id
	app.assert(t, user, http.MethodGet, path, "", http.StatusNotFound, "not_found")
	app.assert(t, user, http.MethodPut, path, `{"name":"x"}`, http.StatusNotFound, "not_found")
	app.assert(t, user, http.MethodPut, path+"/move", `{"folder_id":""}`, http.StatusNotFound, "not_found")
	app.assert(t, user, http.MethodPost, "/v1/templates/favorites", `{"template_id":"`+id+`"}`, http.StatusNotFound, "not_found")
}
