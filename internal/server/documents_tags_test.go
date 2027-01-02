package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// A file with tags becomes a document that is sent, without a single coordinate in the request.
func TestAPI_FromFileWithTags(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	agreement := testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "{{text name=city signer=tenant}}") +
		testpdf.Line(72, 200, "{{signature signer=tenant}}") + testpdf.Line(72, 100, "{{signature signer=2}}")})
	const signers = `"name":"Lease","send":true,"signers":[
		{"role":"tenant","name":"Ann","delivery":"link","order":1},{"role":"owner","name":"Bob","delivery":"link","order":2}]`

	got := app.send(t, user, http.MethodPost, "/v1/documents", fileBody(signers, agreement))

	doc := createdFrom(t, got)
	if len(doc.Links) != 2 || doc.Links[0].SigningURL == "" {
		t.Errorf("document = %.800s", got.body)
	}

	app.nothingStored(t, func() {
		wrong := testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "{{text signer=nobody}}")})
		app.assert(t, user, http.MethodPost, "/v1/documents", fileBody(signers, wrong), http.StatusUnprocessableEntity, "tags_invalid")
		app.assert(t, user, http.MethodPost, "/v1/templates", templateFiles("Lease",
			testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "{{nonsense}}")})),
			http.StatusUnprocessableEntity, "tags_invalid")
	})
}

// The editor gets the fields of the form and of the tags with the pages, and the signer that each tag names.
func TestAPI_PagesWithFields(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	file := testpdf.AcroForm(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 500, "{{date signer=Client}}")},
		testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (city)")).Build()

	got := app.send(t, user, http.MethodPost, "/v1/templates/"+id+"/pages", form(t, file, nil))

	var added struct {
		Pages  []docform.Page  `json:"pages"`
		Fields []docform.Field `json:"fields"`
		// by the id of a field
		FieldSigners map[string]string `json:"field_signers"`
		Import       struct {
			FormFields int `json:"form_fields"`
			TagFields  int `json:"tag_fields"`
		} `json:"import"`
	}
	if err := json.Unmarshal(got.Data, &added); err != nil || got.status != http.StatusOK || len(added.Pages) != 1 || len(added.Fields) != 2 {
		t.Fatalf("add pages: %d %s", got.status, got.body)
	}
	city, date := added.Fields[0], added.Fields[1]
	if city.ExternalName != "city" || city.RoleID != "" || city.Places[0].PageID != added.Pages[0].ID || date.Type != docform.TypeDate {
		t.Errorf("fields = %+v", added.Fields)
	}
	if len(added.FieldSigners) != 1 || added.FieldSigners[date.ID] != "Client" || added.Import.FormFields != 1 || added.Import.TagFields != 1 {
		t.Errorf("signers %v, import %+v", added.FieldSigners, added.Import)
	}
	app.assert(t, as(t, testutil.User2, ""), http.MethodPost, "/v1/templates/"+id+"/pages", form(t, file, nil), http.StatusNotFound, "not_found")
}
