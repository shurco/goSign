package pdfimport

import (
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// tagged is a file of one page with a line for each text.
func tagged(texts ...string) []byte {
	var content string
	for i, s := range texts {
		content += testpdf.Line(72, float64(700-60*i), s)
	}
	return testpdf.Build(testpdf.Page{W: 612, H: 792, Content: content})
}

func TestImport_Tags(t *testing.T) {
	b := newBench(t)
	template := newTemplate()
	file := tagged("{{signature signer=Client}}", `{{text name="Tax id" signer=2 width=160 optional}}`,
		"{{date}}", "{{radio name=size options=S signer=Client}}", "{{radio name=size options=M signer=client}}", "{{nonsense}}")

	report, err := b.importer.Create(t.Context(), org, template, upload(file))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	content := b.template(template.ID).Content
	if got := names(content.Fields); !slices.Equal(got, []string{"", "Tax id", "", "size"}) {
		t.Fatalf("fields = %q", got)
	}
	if len(content.Roles) != 2 || content.Roles[0].Name != "Client" || content.Roles[1].Name != "" {
		t.Fatalf("roles = %+v", content.Roles)
	}
	sign, id, date, size := content.Fields[0], content.Fields[1], content.Fields[2], content.Fields[3]
	client, second := content.Roles[0].ID, content.Roles[1].ID
	if sign.RoleID != client || id.RoleID != second || date.RoleID != client || size.RoleID != client {
		t.Errorf("signers = %s %s %s %s", sign.RoleID, id.RoleID, date.RoleID, size.RoleID)
	}
	if w, h := sign.Places[0].W*612, sign.Places[0].H*792; w < 119.9 || h < 39.9 || !sign.Required {
		t.Errorf("signature of %g x %g, required %v", w, h, sign.Required)
	}
	if w := id.Places[0].W * 612; w < 159.9 || w > 160.1 || id.Required || id.ExternalName != "Tax id" {
		t.Errorf("text of width %g: %+v", w, id)
	}
	if date.Default != docform.SigningDate {
		t.Errorf("date = %+v", date)
	}
	if len(size.Options) != 2 || len(size.Places) != 2 || size.Places[1].OptionID != size.Options[1].ID {
		t.Errorf("radio = %+v", size)
	}
	if problems := content.CheckShape(); len(problems) > 0 {
		t.Errorf("the form cannot be stored: %+v", problems)
	}
	s := report.Summary
	if s.TagFields != 4 || s.FormFields != 0 || len(s.Problems) != 1 {
		t.Fatalf("summary = %+v", s)
	}
	if p := s.Problems[0]; p.Code != "unknown_type" || p.Page != 1 || p.PageID != content.Pages[0].ID || p.Text != "{{nonsense}}" || p.W <= 0 {
		t.Errorf("problem = %+v", p)
	}
}

// The tags of all types make a form that can be stored.
func TestImport_TagsOfAllTypes(t *testing.T) {
	b := newBench(t)
	content := b.create(tagged("{{text}}", "{{number format=usd}}", "{{signature}}", "{{initials}}", "{{image}}",
		"{{file}}", "{{checkbox}}", "{{select options=a;b}}", "{{multiple options=a;b}}", "{{stamp}}", "{{phone}}")).Content

	if len(content.Fields) != 11 {
		t.Fatalf("%d fields, want 11", len(content.Fields))
	}
	if problems := content.CheckShape(); len(problems) > 0 {
		t.Errorf("the form cannot be stored: %+v", problems)
	}
}

// The editor gets the signer of each tag and finds them among its own.
func TestImport_TagsOfAddedPages(t *testing.T) {
	b := newBench(t)
	id := b.create(onePage("", testpdf.File{})).ID

	pages, fields, report, err := b.importer.AddPages(t.Context(), org, id, upload(tagged("{{text signer=Client}}", "{{text}}")))
	if err != nil {
		t.Fatalf("add pages: %v", err)
	}
	if len(fields.Fields) != 2 || report.Summary.TagFields != 2 || fields.Fields[0].Places[0].PageID != pages[0].ID {
		t.Fatalf("fields = %+v, summary %+v", fields, report.Summary)
	}
	if len(fields.Signers) != 1 || fields.Signers[fields.Fields[0].ID] != "Client" {
		t.Errorf("signers = %v", fields.Signers)
	}
}

// A strict import refuses a wrong tag and a signer that the request does not have, and stores nothing.
func TestImport_StrictTags(t *testing.T) {
	b := newBench(t)
	templates, rows, onDisk := b.stored()
	free := func(pgx.Tx) (bool, error) { return false, nil }
	use := func(pgx.Tx, []docform.Page, Imported) error { t.Error("use of refused files"); return nil }

	for name, tc := range map[string]struct {
		text    string
		signers []string
		code    string
	}{
		"wrong type":     {"{{nonsense}}", nil, "unknown_type"},
		"foreign signer": {"{{text signer=boss}}", []string{"client"}, "unknown_signer"},
		"second of one":  {"{{text signer=2}}", []string{"client"}, "unknown_signer"},
		"no signers":     {"{{text}}", []string{}, "unknown_signer"},
		"too many":       {"{{text signer=11}}", nil, "too_many_signers"},
	} {
		options := Options{Tags: true, Strict: true, OnlySigners: tc.signers}
		_, err := b.importer.Pages(t.Context(), org, uuid.NewV4().String(), []Upload{upload(tagged(tc.text))}, options, docform.MaxFields, free, use)
		status, code, data := answerOf(t, err)
		problems, _ := data["problems"].([]any)
		if status != 422 || code != "tags_invalid" || len(problems) != 1 {
			t.Fatalf("%s: %d %q %v (%v)", name, status, code, data, err)
		}
		if got := problems[0].(map[string]any); got["code"] != tc.code || got["page"] != 1.0 {
			t.Errorf("%s: problem = %v, want %s", name, got, tc.code)
		}
	}
	if gotTemplates, gotRows, gotOnDisk := b.stored(); gotTemplates != templates || gotRows != rows || gotOnDisk != onDisk {
		t.Errorf("stored = %d templates, %d rows, %d files, want nothing new", gotTemplates, gotRows, gotOnDisk)
	}
}

// Fields of the form and of the tags are counted apart, and tags turned off stay text.
func TestImport_FormAndTags(t *testing.T) {
	b := newBench(t)
	data := testpdf.AcroForm(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 500, "{{date}}")},
		testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (a)")).Build()

	report, err := b.importer.Create(t.Context(), org, newTemplate(), upload(data))
	if err != nil || report.Summary.FormFields != 1 || report.Summary.TagFields != 1 {
		t.Fatalf("summary = %+v, %v", report.Summary, err)
	}

	var fields []docform.Field
	_, err = b.importer.Pages(t.Context(), org, uuid.NewV4().String(), []Upload{upload(data)}, Options{}, docform.MaxFields,
		func(pgx.Tx) (bool, error) { return false, nil },
		func(_ pgx.Tx, _ []docform.Page, found Imported) error {
			fields = found.Fields
			return errors.New("seen enough")
		})
	if err == nil || len(fields) != 0 {
		t.Errorf("fields = %+v, %v, want none", fields, err)
	}
}
