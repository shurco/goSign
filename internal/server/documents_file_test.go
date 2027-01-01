package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
	"github.com/shurco/gosign/pkg/pdf/verify"
)

// sheet is a PDF with so many pages.
func sheet(pages int) []byte {
	return testpdf.Build(slices.Repeat([]testpdf.Page{{W: 612, H: 792, Content: testpdf.Line(72, 700, "Agreement")}}, pages)...)
}

// fileBody is the JSON of a document from the files, with the rest of the request behind them.
func fileBody(rest string, files ...[]byte) string {
	encoded := make([]string, len(files))
	for i, file := range files {
		encoded[i] = `{"content_base64":"` + base64.StdEncoding.EncodeToString(file) + `"}`
	}
	return `{"files":[` + strings.Join(encoded, ",") + `],` + rest + `}`
}

// fileForm is the same as a multipart form with the data as a value.
func fileForm(t *testing.T, data string, files ...[]byte) string {
	t.Helper()

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.SetBoundary(formBoundary); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteField("data", data); err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		part, err := w.CreateFormFile("file", "contract.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

// oneSigner is the request for a sent document with a text and a signature on the first page.
const oneSigner = `"name":"Lease","send":true,
	"signers":[{"role":"tenant","name":"Ann","delivery":"link","order":1}],
	"fields":[{"type":"text","name":"city","signer":"tenant","page":1,"x":0.1,"y":0.1,"w":0.3,"h":0.05,"required":true},
		{"type":"signature","name":"sign","signer":"tenant","page":1,"x":0.1,"y":0.8,"w":0.3,"h":0.1,"required":true}]`

type created struct {
	paper
	ExternalID string          `json:"external_id"`
	Metadata   map[string]any  `json:"metadata"`
	Fields     json.RawMessage `json:"form"`
	Links      []struct {
		Delivery   string `json:"delivery"`
		SigningURL string `json:"signing_url"`
	} `json:"signers"`
}

func createdFrom(t *testing.T, got answer) (doc created) {
	t.Helper()

	if err := json.Unmarshal(got.Data, &doc); err != nil || got.status != http.StatusCreated {
		t.Fatalf("document: %d %.500s, %v, want 201", got.status, got.body, err)
	}
	if err := json.Unmarshal(got.Data, &doc.paper); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestCreateDocument_FromFile(t *testing.T) {
	for name, body := range map[string]func(*testing.T) string{
		"form": func(t *testing.T) string { return fileForm(t, "{"+oneSigner+"}", sheet(1), sheet(2)) },
		"JSON": func(*testing.T) string { return fileBody(oneSigner, sheet(1), sheet(2)) },
	} {
		t.Run(name, func(t *testing.T) {
			useDataDir(t)
			app := newAccessApp(t)
			user := as(t, testutil.User1, "")

			doc := createdFrom(t, app.send(t, user, http.MethodPost, "/v1/documents", body(t)))

			token, found := strings.CutPrefix(doc.Links[0].SigningURL, testAppURL+"/s/")
			if doc.Status != "sent" || doc.TemplateID != nil || doc.Title != "Lease" || !found {
				t.Fatalf("document = %+v, want a sent one with its link", doc)
			}
			var page signPage
			if err := json.Unmarshal(app.send(t, auth{}, http.MethodGet, "/v1/sign/"+token, "").Data, &page); err != nil {
				t.Fatal(err)
			}
			signed := app.send(t, auth{}, http.MethodPost, "/v1/sign/"+token+"/complete", fmt.Sprintf(
				`{"values":{"fields[0]":"Riga","fields[1]":%q},"consent":{"version":%q,"locale":"en"}}`, pixel, page.Consent.Version))
			if signed.status != http.StatusOK {
				t.Fatalf("sign: %d %s", signed.status, signed.body)
			}
			app.runJobs(t)

			file := app.send(t, user, http.MethodGet, "/v1/documents/"+doc.ID+"/file", "")
			assertQR(t, name, file, doc.ID)
			report := answerData[checkedFile](t, app.checkFile(t, []byte(file.body)))
			if report.Status != verify.StatusUntrusted || len(report.Signatures) != 1 || !report.Signatures[0].IssuedHere ||
				report.Document == nil || report.Document.ID != doc.ID {
				t.Errorf("verify = %+v, want our signature of the document", report)
			}
			pdfsig(t, []byte(file.body))
		})
	}
}

// pdfsig has poppler check the signature, where it is installed.
func pdfsig(t *testing.T, file []byte) {
	t.Helper()

	tool, err := exec.LookPath("pdfsig")
	if err != nil {
		t.Log("pdfsig is not installed, the file is checked only by our own verification")
		return
	}
	path := filepath.Join(t.TempDir(), "signed.pdf")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(tool, path).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Signature is Valid") {
		t.Errorf("pdfsig: %v\n%s", err, out)
	}
}

// nothingStored fails the test if the requests of refused have left a row or a file.
func (a accessApp) nothingStored(t *testing.T, refused func()) {
	t.Helper()

	var before, after int
	count := `SELECT (SELECT count(*) FROM file) + (SELECT count(*) FROM job)`
	documents, files := a.documentData(t), storedFiles(t)
	if err := a.pool.QueryRow(t.Context(), count).Scan(&before); err != nil {
		t.Fatal(err)
	}
	refused()
	if err := a.pool.QueryRow(t.Context(), count).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if a.documentData(t) != documents || after != before || storedFiles(t) != files {
		t.Errorf("rows and jobs %d, files %d, want %d and %d, and the same documents", after, storedFiles(t), before, files)
	}
}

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

// An id is the name of one document: a repeated request makes no second file, and the id of a foreign
// organization is a 404 that stores nothing.
func TestCreateDocument_SameID(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user, other := as(t, testutil.User1, ""), as(t, testutil.User2, "")
	body := fileBody(`"id":"`+uuid.NewString()+`",`+oneSigner, sheet(1))

	first := createdFrom(t, app.send(t, user, http.MethodPost, "/v1/documents", body))
	app.nothingStored(t, func() {
		app.assert(t, other, http.MethodPost, "/v1/documents", body, http.StatusNotFound, "not_found")
	})
	files := storedFiles(t)
	second := createdFrom(t, app.send(t, user, http.MethodPost, "/v1/documents", body))
	if second.ID != first.ID || storedFiles(t) != files || second.Links[0].SigningURL != first.Links[0].SigningURL {
		t.Errorf("repeat = %+v with %d files, want the first document and %d files", second, storedFiles(t), files)
	}
	var issued int
	err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM document_event WHERE document_id = $1 AND type = 'signer.link_issued'`, first.ID).Scan(&issued)
	if err != nil || issued != 2 {
		t.Errorf("signer.link_issued = %d, %v, want one for each answer with the link", issued, err)
	}
	app.assert(t, other, http.MethodGet, "/v1/documents/"+first.ID, "", http.StatusNotFound, "not_found")
}

// A repeated form has another boundary and the same key: one document, one set of files, one answer. The
// answer has links, so only its first sender gets it again.
func TestIdempotency_DocumentFromFile(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user, key := as(t, testutil.User1, ""), uuid.NewString()
	body := fileForm(t, "{"+oneSigner+"}", sheet(1))

	first := app.post(t, user, "/v1/documents", body, key)
	files := storedFiles(t)
	second := app.post(t, user, "/v1/documents", body, key)

	createdFrom(t, first)
	if second.body != first.body || second.header.Get("Idempotency-Replayed") != "true" || storedFiles(t) != files {
		t.Errorf("replay: %d %s with %d files, want %s and %d files", second.status, second.body, storedFiles(t), first.body, files)
	}
	sameOrg := app.asKey(t, testutil.User1.OrganizationID)
	assertAnswer(t, "another sender", app.post(t, sameOrg, "/v1/documents", body, key), http.StatusUnprocessableEntity, "idempotency_key_reused")
}
