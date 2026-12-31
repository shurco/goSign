package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// The signer can read the whole document before they sign. It has nothing that anybody has typed.
func TestSignDocument_PagesWithoutAnswers(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann", "bob")
	id, _ := app.upload(t, o.owner, testpdf.Build(
		testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "FIRSTPAGE")},
		testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "SECONDPAGE")},
	))
	// The fields and the roles of the contract, on the first page of the upload.
	app.exec(t, `UPDATE template t SET name = 'Contract', submitters = c.submitters,
		fields = replace(c.fields::text, c.schema -> 0 ->> 'attachment_id', t.schema -> 0 ->> 'attachment_id')::jsonb
		FROM template c WHERE t.id = $1 AND c.id = $2`, id, o.template)
	p := o.newPaper(t, o.owner, id, true, linkSigner("ann", ""), linkSigner("bob", ""))
	ann, bob := o.token(t, o.owner, p, 0), o.token(t, o.owner, p, 1)

	o.assertSigner(t, "before the turn", bob, http.MethodGet, "/document", "", http.StatusConflict, "not_your_turn")
	o.assertSigner(t, "draft of ann", ann, http.MethodPut, "/draft", `{"values":{"field-ann":"DRAFTOFANN"}}`, http.StatusOK, "")
	assertDocument(t, "ann", o.signer(t, ann, http.MethodGet, "/document", ""))

	o.signPaper(t, ann, "ann")
	o.assertSigner(t, "after signing", ann, http.MethodGet, "/document", "", http.StatusConflict, "already_signed")
	assertDocument(t, "bob", o.signer(t, bob, http.MethodGet, "/document", ""))
}

func assertDocument(t *testing.T, who string, got answer) {
	t.Helper()

	if got.status != http.StatusOK || got.header.Get("Content-Type") != "application/pdf" {
		t.Fatalf("%s: %d %s, want a PDF", who, got.status, got.body)
	}
	if disposition := got.header.Get("Content-Disposition"); !strings.HasPrefix(disposition, "attachment") || !strings.Contains(disposition, "Contract.pdf") {
		t.Errorf("%s: Content-Disposition = %q, want an attachment with the title", who, disposition)
	}
	text := testpdf.Text(t, []byte(got.body))
	first, second := strings.Index(text, "FIRSTPAGE"), strings.Index(text, "SECONDPAGE")
	if first < 0 || second < first {
		t.Errorf("%s: text = %q, want both pages in the order of the form", who, text)
	}
	for _, answer := range []string{"DRAFTOFANN", "Answer of ann"} {
		if strings.Contains(text, answer) {
			t.Errorf("%s: the document has the answer %q", who, answer)
		}
	}
}
