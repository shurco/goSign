package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

func TestCreateDocument_BadFieldLeavesNothing(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	field := func(change string) string {
		return `"name":"Lease","signers":[{"role":"tenant","delivery":"link"}],"fields":[
			{"type":"text","signer":"tenant","page":1,"x":0.1,"y":0.1,"w":0.1,"h":0.1},` + change + `]`
	}

	app.nothingStored(t, func() {
		for key, change := range map[string]string{
			"fields[1].page":   `{"type":"text","signer":"tenant","page":2,"x":0.1,"y":0.1,"w":0.1,"h":0.1}`,
			"fields[1].signer": `{"type":"text","signer":"owner","page":1,"x":0.1,"y":0.1,"w":0.1,"h":0.1}`,
			"fields[1].type":   `{"type":"select","signer":"tenant","page":1,"x":0.1,"y":0.1,"w":0.1,"h":0.1}`,
			"fields[1]":        `{"type":"text","signer":"tenant","page":1,"x":0.95,"y":0.1,"w":0.1,"h":0.1}`,
		} {
			got := app.send(t, user, http.MethodPost, "/v1/documents", fileBody(field(change), sheet(1)))
			assertAnswer(t, key, got, http.StatusUnprocessableEntity, "fields_invalid")
			if !strings.Contains(got.body, `"`+key+`":`) {
				t.Errorf("%s: %s, want a text under this key", key, got.body)
			}
		}
		long := `{"type":"text","name":"` + strings.Repeat("a", 101) + `","signer":"tenant","page":1,"x":0.1,"y":0.1,"w":0.1,"h":0.1}`
		got := app.send(t, user, http.MethodPost, "/v1/documents", fileBody(field(long), sheet(1)))
		assertAnswer(t, "long name", got, http.StatusUnprocessableEntity, "fields_invalid")

		// Refused when the document is sent, after its pages are stored.
		unsigned := `"name":"Lease","send":true,"signers":[{"role":"tenant","delivery":"link"}]`
		got = app.send(t, user, http.MethodPost, "/v1/documents", fileBody(unsigned, sheet(1)))
		assertAnswer(t, "nothing to sign", got, http.StatusUnprocessableEntity, "fields_invalid")

		for name, body := range map[string]string{
			"address":            `{"name":"Lease","files":[{"url":"https://example.com/a.pdf"}]}`,
			"files and template": fileBody(`"name":"Lease","template_id":"`+uuid.NewString()+`"`, sheet(1)),
			"fields alone":       `{"name":"Lease","fields":[{"type":"text"}]}`,
			"not base64":         `{"name":"Lease","files":[{"content_base64":"%%%"}]}`,
			"form without data":  form(t, sheet(1), nil),
			"zero byte":          fileForm(t, `{"name":"a\u0000"}`, sheet(1)),
			"long external id":   fileBody(`"name":"Lease","external_id":"`+strings.Repeat("a", 256)+`"`, sheet(1)),
		} {
			assertAnswer(t, name, app.send(t, user, http.MethodPost, "/v1/documents", body), http.StatusBadRequest, "validation_failed")
		}
		large := fileBody(`"name":"`+strings.Repeat("a", 4<<20)+`"`, sheet(1))
		app.assert(t, user, http.MethodPost, "/v1/documents", large, http.StatusRequestEntityTooLarge, "validation_failed")
	})
}

func TestCreateDocument_RefusedFile(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	encrypted := testpdf.File{
		Trailer: "/ID [<00> <00>] /Encrypt << /Filter /Adobe.PubSec /V 1 >>", Pages: []testpdf.Page{{W: 612, H: 792}},
	}.Build()
	signed := testpdf.Form(testpdf.Field{Entries: "/FT /Sig /T (sig) /V << /Type /Sig /Filter /Adobe.PPKLite " +
		"/SubFilter /adbe.pkcs7.detached /ByteRange [0 1 2 3] /Contents <3000> >>"}).Build()

	app.nothingStored(t, func() {
		for code, files := range map[string][][]byte{
			"pdf_encrypted":      {encrypted},
			"pdf_signed":         {sheet(1), signed},
			"pdf_too_many_pages": {sheet(501)},
		} {
			got := app.send(t, user, http.MethodPost, "/v1/documents", fileBody(`"name":"Lease"`, files...))
			assertAnswer(t, code, got, http.StatusUnprocessableEntity, code)
		}
	})
}

// What does not need the pages is told before the work on the files: the file here could not be used.
func TestCreateDocument_CheapErrorsFirst(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	unusable := []byte("not a PDF")
	signer := `"signers":[{"role":"tenant","delivery":"link"}]`
	field := `{"type":"%s","signer":"%s","page":1,"x":0.1,"y":0.1,"w":0.1,"h":0.1}`

	app.nothingStored(t, func() {
		for name, data := range map[string]string{
			"type":   `"name":"Lease",` + signer + `,"fields":[` + fmt.Sprintf(field, "select", "tenant") + `]`,
			"signer": `"name":"Lease",` + signer + `,"fields":[` + fmt.Sprintf(field, "text", "owner") + `]`,
		} {
			got := app.send(t, user, http.MethodPost, "/v1/documents", fileBody(data, unusable))
			assertAnswer(t, name, got, http.StatusUnprocessableEntity, "fields_invalid")
		}
		for name, data := range map[string]string{
			"no title":  signer,
			"two roles": `"name":"Lease","signers":[{"role":"a","delivery":"link"},{"role":"a","delivery":"link"}]`,
			"metadata":  `"name":"Lease",` + signer + `,"metadata":{"a":"` + strings.Repeat("a", 16<<10) + `"}`,
		} {
			got := app.send(t, user, http.MethodPost, "/v1/documents", fileBody(data, unusable))
			assertAnswer(t, name, got, http.StatusBadRequest, "validation_failed")
		}
	})
}
