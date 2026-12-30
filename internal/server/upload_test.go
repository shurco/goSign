package server

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// pdfFile is the content of a PDF.
func pdfFile(t *testing.T) string {
	t.Helper()

	file, err := os.ReadFile("../../fixtures/testfiles/testfile12.pdf")
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	return string(file)
}

// pdfBody is a request that adds the pages of a PDF to a template.
func pdfBody(t *testing.T) string {
	t.Helper()
	return form(t, []byte(pdfFile(t)), map[string]string{"append": "true"})
}

// addPage stores the row of a page of the organization, without its bytes, and returns its id.
func (a accessApp) addPage(t *testing.T, orgID string) string {
	t.Helper()

	id := uuid.NewString()
	a.exec(t, `
		INSERT INTO file (id, organization_id, kind, backend, storage_key, sha256, size, mime)
		VALUES ($1, $2, 'page', 'local', $1::uuid::text, sha256('page'), 4, 'application/pdf')
	`, id, orgID)
	return id
}

// upload makes a template from the file and returns its id and the warnings.
func (a accessApp) upload(t *testing.T, sender auth, data []byte) (string, []string) {
	t.Helper()

	got := a.send(t, sender, http.MethodPost, "/v1/templates/from-file", form(t, data, map[string]string{"name": "Uploaded"}))
	var created struct {
		ID       string   `json:"id"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated {
		t.Fatalf("upload: %d %s", got.status, got.body)
	}
	return created.ID, created.Warnings
}

func TestUpload_Warnings(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	link := testpdf.Form(testpdf.Field{Entries: "/Subtype /Link /A << /S /URI /URI (https://example.com) >>"}).Build()
	looseFont := testpdf.File{
		Objects: []string{"<< /Type /Font /Subtype /TrueType /BaseFont /Calibri /Encoding /WinAnsiEncoding >>"},
		Pages:   []testpdf.Page{{W: 612, H: 792, Extra: "/Resources << /Font << /F2 4 0 R >> >>", Content: "BT /F2 24 Tf 72 700 Td (ABC) Tj ET"}},
	}.Build()

	for name, tc := range map[string]struct {
		data []byte
		want []string
	}{
		"plain": {testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "TEXT")}), nil},
		"link":  {link, []string{"links_removed"}},
		"font":  {looseFont, []string{"fonts_not_embedded"}},
	} {
		t.Run(name, func(t *testing.T) {
			id, warnings := app.upload(t, user, tc.data)
			if !slices.Equal(warnings, tc.want) {
				t.Errorf("warnings = %q, want %q", warnings, tc.want)
			}
			template := app.template(t, user, id)
			picture := template.Documents[0].PreviewImages[0]
			for _, address := range []string{picture.URL, picture.ThumbURL} {
				if got := app.send(t, auth{}, http.MethodGet, address, ""); got.status != http.StatusOK || got.header.Get("Content-Type") != "image/jpeg" {
					t.Errorf("GET %s: %d %s", address, got.status, got.header.Get("Content-Type"))
				}
			}
		})
	}
}

// A page that the editor has removed can come back: it still belongs to the organization.
func TestTemplate_RemovedPageComesBack(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id, _ := app.upload(t, user, testpdf.Build(testpdf.Page{W: 612, H: 792}, testpdf.Page{W: 792, H: 612}))
	pages := app.template(t, user, id).Schema
	first, second := pages[0].AttachmentID, pages[1].AttachmentID
	path := "/v1/templates/" + id
	documents := func() (ids []string) {
		for _, document := range app.template(t, user, id).Documents {
			ids = append(ids, document.ID)
		}
		return ids
	}

	app.assert(t, user, http.MethodPut, path, schemaBody(first), http.StatusOK, "")
	if got := documents(); !slices.Equal(got, []string{first}) {
		t.Errorf("documents = %v, want only the page that is left", got)
	}
	app.assert(t, user, http.MethodPut, path, schemaBody(second, first), http.StatusOK, "")
	if got := documents(); !slices.Equal(got, []string{second, first}) {
		t.Errorf("documents = %v, want both pages in the order of the schema", got)
	}
	foreign := app.addPage(t, testutil.User2.OrganizationID)
	app.assert(t, user, http.MethodPut, path, schemaBody(first, foreign), http.StatusBadRequest, "validation_failed")
}
