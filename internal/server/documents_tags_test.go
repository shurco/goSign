package server

import (
	"net/http"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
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
