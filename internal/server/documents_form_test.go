package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// A form of the document itself has the limits of the form of a template, with a new draft and a changed one.
func TestDocuments_OwnFormLimits(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	draft := paperFrom(t, app.send(t, user, http.MethodPost, "/v1/documents", `{"title":"Own","form":{"roles":[]}}`), http.StatusCreated)
	before := app.documentData(t)

	long := `{"title":"Own","form":{"fields":[{"id":"f1","name":"` + strings.Repeat("a", 101) + `"}]}}`
	large := `{"title":"` + strings.Repeat("a", 4<<20) + `","form":{"roles":[]}}`
	for method, path := range map[string]string{http.MethodPost: "/v1/documents", http.MethodPatch: "/v1/documents/" + draft.ID} {
		got := app.send(t, user, method, path, long)
		assertAnswer(t, method+", long name", got, http.StatusUnprocessableEntity, "fields_invalid")
		if !strings.Contains(got.body, `"f1":`) {
			t.Errorf("%s: %s, want a text for the field", method, got.body)
		}
		app.assert(t, user, method, path, large, http.StatusRequestEntityTooLarge, "validation_failed")
	}
	if app.documentData(t) != before {
		t.Error("a refused request changed the data")
	}
}

// A document from a file with a filled form asks only for what the file leaves empty.
func TestCreateDocument_FilledForm(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	file := testpdf.AcroForm(testpdf.Page{W: 612, H: 792},
		testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (name) /V (Ann) /AP << /N 6 0 R >>"),
		testpdf.Widget(72, 600, 272, 620, "/FT /Tx /T (city)"),
		testpdf.ValueAppearance()).Build()

	const draft = `"name":"Lease","signers":[{"role":"tenant","name":"Ann","delivery":"link"}]`
	doc := createdFrom(t, app.send(t, user, http.MethodPost, "/v1/documents", fileBody(draft, file)))

	var got docform.Form
	if err := json.Unmarshal(doc.Fields, &got); err != nil || len(got.Fields) != 1 || got.Fields[0].ExternalName != "city" {
		t.Errorf("fields = %+v, %v, want only the empty one", got.Fields, err)
	}
}
