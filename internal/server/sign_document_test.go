package server

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// The values that the sender wrote into the form are a part of what the signer agrees to.
func TestSignDocument_ValuesOfTheSender(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann", "bob")
	field := func(id, role, value, more string, y float64) string {
		return fmt.Sprintf(`{"id":%q,"role_id":%q,"name":%q,"type":"text","read_only":true,"default":%q,%s
			"places":[{"page_id":"PAGE","x":0.5,"y":%g,"w":0.4,"h":0.05}]}`, id, role, id, value, more, y)
	}
	fields := "[" + strings.Join([]string{
		field("price", "ann", "PRICEFORANN", "", 0.1),
		field("terms", "bob", "TERMSFORBOB", "", 0.2),
		field("note", "ann", "HIDDENNOTE", `"rules":[{"action":"show","match":"all",
			"when":[{"field_id":"field-ann","op":"equals","value":"SHOWNOTE"}]}],`, 0.3),
		field("day", "ann", "{{date}}", "", 0.4),
	}, ",") + "]"
	o.exec(t, `UPDATE template SET content = jsonb_set(content, '{fields}',
		content -> 'fields' || replace($2, 'PAGE', content -> 'pages' -> 0 ->> 'id')::jsonb) WHERE id = $1`,
		o.template, fields)
	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""), linkSigner("bob", ""))
	ann, bob := o.token(t, o.owner, p, 0), o.token(t, o.owner, p, 1)

	assertValues := func(step, token string, noteShown bool) {
		t.Helper()
		got := o.signer(t, token, http.MethodGet, "/document", "")
		if got.status != http.StatusOK {
			t.Fatalf("%s: %d %s, want a PDF", step, got.status, got.body)
		}
		text := testpdf.Text(t, []byte(got.body))
		if !strings.Contains(text, "PRICEFORANN") || !strings.Contains(text, "TERMSFORBOB") {
			t.Errorf("%s: text = %q, want the values of the sender for both roles", step, text)
		}
		if strings.Contains(text, "HIDDENNOTE") != noteShown {
			t.Errorf("%s: text = %q, want the conditional value shown: %t", step, text, noteShown)
		}
		for _, answer := range []string{"SHOWNOTE", "Answer of ann", "{{date}}"} {
			if strings.Contains(text, answer) {
				t.Errorf("%s: the document has %q", step, answer)
			}
		}
		// The date of signing is not known before the signing.
		if regexp.MustCompile(`\d\d/\d\d/\d{4}`).MatchString(text) {
			t.Errorf("%s: text = %q, want no date of signing", step, text)
		}
	}

	assertValues("no draft", ann, false)
	o.assertSigner(t, "draft of ann", ann, http.MethodPut, "/draft", `{"values":{"field-ann":"SHOWNOTE"}}`, http.StatusOK, "")
	assertValues("the draft shows the field", ann, true)
	o.signPaper(t, ann, "ann") // the answer is not SHOWNOTE
	assertValues("for bob", bob, false)
}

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
	app.exec(t, `UPDATE template t SET name = 'Contract', content = t.content || jsonb_build_object(
		'roles', c.content -> 'roles',
		'fields', replace((c.content -> 'fields')::text, c.content -> 'pages' -> 0 ->> 'id', t.content -> 'pages' -> 0 ->> 'id')::jsonb)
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
