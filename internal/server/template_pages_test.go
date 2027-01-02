package server

import (
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Pages that the template has no room for are refused before anybody saves them.
func TestTemplatePages_NoRoom(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	app.exec(t, `
		UPDATE template SET content = jsonb_set(content, '{pages}',
			(SELECT jsonb_agg(jsonb_build_object('id', n::text, 'file_id', gen_random_uuid()::text)) FROM generate_series(1, $2::int) n))
		WHERE id = $1
	`, id, docform.MaxPages)

	got := app.send(t, user, http.MethodPost, "/v1/templates/"+id+"/pages", form(t, testpdf.Build(testpdf.Page{W: 612, H: 792}), nil))
	assertAnswer(t, "no room", got, http.StatusUnprocessableEntity, webutil.CodePDFTooManyPages)
}

// A file without append takes the place of the pages, and the fields that stood on them go.
func TestAttachFile_Replace(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id := app.newTemplate(t, user)
	old := app.addPage(t, testutil.User1.OrganizationID)
	app.assert(t, user, http.MethodPut, "/v1/templates/"+id, saveBody(t, oneField(old), 1), http.StatusOK, "")

	file := testpdf.Build(testpdf.Page{W: 612, H: 792})
	app.assert(t, user, http.MethodPost, "/v1/templates/"+id+"/from-file", form(t, file, nil), http.StatusOK, "")

	got := app.content(t, user, id).Content
	if len(got.Fields) != 0 || len(got.Pages) != 1 || got.Pages[0].FileID == old {
		t.Errorf("content = %+v, want one new page and no field", got)
	}
}
