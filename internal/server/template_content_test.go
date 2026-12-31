package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// categoryOf reads the column: GET does not answer with it.
func (a accessApp) categoryOf(t *testing.T, id string) string {
	t.Helper()

	var category string
	if err := a.pool.QueryRow(t.Context(), `SELECT COALESCE(category, '') FROM template WHERE id = $1`, id).Scan(&category); err != nil {
		t.Fatalf("read the category: %v", err)
	}
	return category
}

// templateContent is the part of a template that the editor works with.
type templateContent struct {
	Name     string       `json:"name"`
	Content  docform.Form `json:"content"`
	Revision int64        `json:"revision"`
}

func (a accessApp) content(t *testing.T, sender auth, id string) templateContent {
	t.Helper()

	got := a.send(t, sender, http.MethodGet, "/v1/templates/"+id, "")
	var template templateContent
	if err := json.Unmarshal(got.Data, &template); err != nil || got.status != http.StatusOK {
		t.Fatalf("get template: %d %s", got.status, got.body)
	}
	return template
}

// saveBody is the body of a save of the form.
func saveBody(t *testing.T, form docform.Form, revision int64) string {
	t.Helper()

	body, err := json.Marshal(map[string]any{"content": form, "revision": revision})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// oneField is a form with one signer, one page and one text field.
func oneField(page string) docform.Form {
	return docform.Form{
		Version: docform.Version,
		Roles:   []docform.Role{{ID: "r1", Name: "Tenant"}},
		Pages:   []docform.Page{{ID: page, FileID: page, Name: "Page"}},
		Fields: []docform.Field{{
			ID: "f1", Type: docform.TypeText, RoleID: "r1", Name: "City",
			Places: []docform.Place{{PageID: page, X: 1.0 / 3, Y: 0.1, W: 0.2, H: 0.1}},
		}},
	}
}

// contentBody is a save of a form that has the pages and nothing else.
func contentBody(revision int64, ids ...string) string {
	pages := make([]docform.Page, len(ids))
	for i, id := range ids {
		pages[i] = docform.Page{ID: id, FileID: id, Name: fmt.Sprintf("page_%d", i+1)}
	}
	body, _ := json.Marshal(map[string]any{
		"name": "Saved", "revision": revision, "content": docform.Form{Version: docform.Version, Pages: pages},
	})
	return string(body)
}

// savePages sends contentBody with the revision that the template has now.
func (a accessApp) savePages(t *testing.T, sender auth, id string, ids ...string) answer {
	t.Helper()

	var revision int64
	if err := a.pool.QueryRow(t.Context(), `SELECT revision FROM template WHERE id = $1`, id).Scan(&revision); err != nil {
		t.Fatalf("read the revision: %v", err)
	}
	return a.send(t, sender, http.MethodPut, "/v1/templates/"+id, contentBody(revision, ids...))
}

// save is savePages that has to succeed.
func (a accessApp) save(t *testing.T, sender auth, id string, ids ...string) {
	t.Helper()

	assertAnswer(t, "save", a.savePages(t, sender, id, ids...), http.StatusOK, "")
}

// Of two saves that were made from the same revision, the second one changes nothing.
func TestTemplateContent_Conflict(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	path := "/v1/templates/" + id
	page := app.addPage(t, testutil.User1.OrganizationID)
	start := app.content(t, user, id)
	if start.Revision != 1 || start.Content.Version != docform.Version || len(start.Content.Pages) != 0 {
		t.Fatalf("new template = %+v, want the revision 1 of an empty form", start)
	}

	first := oneField(page)
	first.Pages[0].SHA256 = "made up"
	got := app.send(t, user, http.MethodPut, path, saveBody(t, first, start.Revision))
	if got.status != http.StatusOK || !strings.Contains(got.body, `"revision":2`) {
		t.Fatalf("first save: %d %s, want the revision 2", got.status, got.body)
	}
	app.assert(t, user, http.MethodPut, path, saveBody(t, docform.Form{Version: docform.Version}, start.Revision), http.StatusConflict, "template_changed")

	stored := app.content(t, user, id)
	if stored.Revision != 2 || len(stored.Content.Fields) != 1 || stored.Content.Title != "Mine" {
		t.Errorf("stored = %+v, want the form of the first save under the name of the template", stored)
	}
	if hash := stored.Content.Pages[0].SHA256; hash == "made up" || len(hash) != 64 {
		t.Errorf("hash of the page = %q, want the one of the file", hash)
	}
	if x := stored.Content.Fields[0].Places[0].X; x != 0.333333 {
		t.Errorf("x = %v, want six digits", x)
	}

	// A new name is a change too, a new category is none.
	app.assert(t, user, http.MethodPut, path, `{"category":"legal"}`, http.StatusOK, "")
	app.assert(t, user, http.MethodPut, path, `{"name":"Lease"}`, http.StatusOK, "")
	app.assert(t, user, http.MethodPut, path, `{"name":"Late","category":"business","revision":2}`, http.StatusConflict, "template_changed")
	if got := app.content(t, user, id); got.Revision != 3 || got.Name != "Lease" || app.categoryOf(t, id) != "legal" {
		t.Errorf("template = %+v in %q, want the revision 3, Lease in legal", got, app.categoryOf(t, id))
	}
}

func TestTemplateContent_ForeignOrg(t *testing.T) {
	app := newAccessApp(t)
	owner := as(t, testutil.User1, "")
	stranger := as(t, testutil.User2, "")
	id := app.newTemplate(t, owner)
	path := "/v1/templates/" + id
	own := app.addPage(t, testutil.User1.OrganizationID)
	before := app.templateData(t)

	for name, template := range map[string]string{"foreign": path, "missing": "/v1/templates/" + uuid.NewString()} {
		for _, body := range []string{
			saveBody(t, docform.Form{Version: docform.Version}, 1),
			saveBody(t, oneField(own), 1), // the page is foreign to the stranger as well
			saveBody(t, oneField(own), 7),
		} {
			assertAnswer(t, name, app.send(t, stranger, http.MethodPut, template, body), http.StatusNotFound, "not_found")
		}
	}
	if app.templateData(t) != before {
		t.Error("a refused request changed the data")
	}
}

func TestTemplateContent_Invalid(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	path := "/v1/templates/" + id
	page := app.addPage(t, testutil.User1.OrganizationID)
	before := app.templateData(t)

	for name, tt := range map[string]struct {
		change func(*docform.Form)
		key    string // of data.fields
	}{
		"type":    {func(f *docform.Form) { f.Fields[0].Type = "payment" }, "f1"},
		"page":    {func(f *docform.Form) { f.Fields[0].Places[0].PageID = "gone" }, "f1"},
		"role":    {func(f *docform.Form) { f.Fields[0].RoleID = "gone" }, "f1"},
		"option":  {func(f *docform.Form) { f.Fields[0].Places[0].OptionID = "gone" }, "f1"},
		"outside": {func(f *docform.Form) { f.Fields[0].Places[0].X = 0.9 }, "f1"},
		"itself": {func(f *docform.Form) {
			f.Fields[0].Rules = []docform.Rule{{Action: docform.ActionShow, Match: docform.MatchAll, When: []docform.Condition{{FieldID: "f1", Op: docform.OpIsEmpty}}}}
		}, "f1"},
		"signers": {func(f *docform.Form) { f.Roles = make([]docform.Role, docform.MaxRoles+1) }, ""},
	} {
		form := oneField(page)
		tt.change(&form)
		got := app.send(t, user, http.MethodPut, path, saveBody(t, form, 1))
		var data struct {
			Fields map[string]string `json:"fields"`
		}
		if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusUnprocessableEntity || got.Code != "fields_invalid" || data.Fields[tt.key] == "" {
			t.Errorf("%s: %d %s, want fields_invalid with a text under %q", name, got.status, got.body, tt.key)
		}
	}

	for name, body := range map[string]string{
		"no revision":      `{"content":{"version":1}}`,
		"content as text":  `{"content":"x","revision":1}`,
		"revision as text": `{"content":{"version":1},"revision":"1"}`,
		"empty name":       `{"name":""}`,
		"long name":        `{"name":"` + strings.Repeat("я", 256) + `"}`,
		"old shape":        `{"name":"Kept","fields":[]}`,
	} {
		assertAnswer(t, name, app.send(t, user, http.MethodPut, path, body), http.StatusBadRequest, "validation_failed")
	}
	if app.templateData(t) != before {
		t.Error("a refused request changed the data")
	}
}

// A short request must not make the server write a long answer, and a long one is not read.
func TestTemplateContent_TooLarge(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	path := "/v1/templates/" + id
	page := app.addPage(t, testutil.User1.OrganizationID)
	before := app.templateData(t)

	form := oneField(page)
	form.Fields[0].Name = strings.Repeat("a", 1<<20)
	form.Fields[0].Places = make([]docform.Place, 10_000)
	got := app.send(t, user, http.MethodPut, path, saveBody(t, form, 1))
	assertAnswer(t, "many places", got, http.StatusUnprocessableEntity, "fields_invalid")
	if len(got.body) > 4<<10 {
		t.Errorf("answer of %d bytes, want a short one", len(got.body))
	}

	app.assert(t, user, http.MethodPut, path, `{"name":"`+strings.Repeat("a", 4<<20)+`"}`, http.StatusRequestEntityTooLarge, "validation_failed")
	// The column holds 100 characters. The name must not be saved without its category.
	app.assert(t, user, http.MethodPut, path, `{"name":"Lease","category":"`+strings.Repeat("я", 101)+`"}`, http.StatusBadRequest, "validation_failed")
	if app.templateData(t) != before {
		t.Error("a refused request changed the data")
	}
}

// The pages of an upload are stored, and the next save adds them to the template.
func TestTemplatePages_Append(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	path := "/v1/templates/" + id
	file := testpdf.Build(testpdf.Page{W: 612, H: 792}, testpdf.Page{W: 792, H: 612}, testpdf.Page{W: 612, H: 792, Rotate: 90})

	got := app.send(t, user, http.MethodPost, path+"/pages", form(t, file, nil))
	var added struct {
		Pages     []docform.Page    `json:"pages"`
		Documents []models.Document `json:"documents"`
	}
	if err := json.Unmarshal(got.Data, &added); err != nil || got.status != http.StatusOK || len(added.Pages) != 3 || len(added.Documents) != 3 {
		t.Fatalf("add pages: %d %s", got.status, got.body)
	}
	for i, want := range []bool{false, true, true} { // wider than high
		picture := added.Documents[i].PreviewImages[0]
		if (picture.Metadata.Width > picture.Metadata.Height) != want || added.Documents[i].ID != added.Pages[i].FileID || len(added.Pages[i].SHA256) != 64 {
			t.Errorf("page %d = %+v, %+v", i+1, added.Pages[i], picture)
		}
		assertAnswer(t, "picture", app.send(t, auth{}, http.MethodGet, picture.URL, ""), http.StatusOK, "")
	}
	stored := app.content(t, user, id)
	if stored.Revision != 1 || len(stored.Content.Pages) != 0 {
		t.Errorf("template = %+v, want it as before", stored)
	}

	form := stored.Content
	form.Pages = added.Pages
	app.assert(t, user, http.MethodPut, path, saveBody(t, form, stored.Revision), http.StatusOK, "")
	if got := app.template(t, user, id); len(got.Schema) != 3 || len(got.Documents) != 3 {
		t.Errorf("saved template = %+v, want the 3 pages", got)
	}

	assertAnswer(t, "no file", app.send(t, user, http.MethodPost, path+"/pages", ""), http.StatusBadRequest, "validation_failed")
}

// The old page of sending reads schema, fields and submitters.
func TestTemplateResponse_OldKeys(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	page := app.addPage(t, testutil.User1.OrganizationID)
	app.assert(t, user, http.MethodPut, "/v1/templates/"+id, saveBody(t, oneField(page), 1), http.StatusOK, "")

	got := app.template(t, user, id)

	if len(got.Submitters) != 1 || got.Submitters[0].ID != "r1" || got.Submitters[0].Name != "Tenant" {
		t.Errorf("submitters = %+v, want the signer of the form", got.Submitters)
	}
	if len(got.Schema) != 1 || got.Schema[0].AttachmentID != page {
		t.Errorf("schema = %+v, want the page", got.Schema)
	}
	if len(got.Fields) != 1 || got.Fields[0].SubmitterID != "r1" || got.Fields[0].Areas[0].AttachmentID != page {
		t.Errorf("fields = %+v, want the field on the page", got.Fields)
	}
	if list := app.send(t, user, http.MethodGet, "/v1/templates", ""); !strings.Contains(list.body, `"submitter_count":1`) {
		t.Errorf("list = %s, want one signer", list.body)
	}
}
