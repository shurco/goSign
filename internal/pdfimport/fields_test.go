package pdfimport

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

var fillable = testpdf.AcroForm(testpdf.Page{W: 612, H: 792},
	testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (client.name) /TU (Your name) /Ff 2 /V (Ann) /AP << /N 7 0 R >>"),
	testpdf.Widget(72, 660, 272, 680, "/FT /Sig /T (sign)"),
	testpdf.Widget(72, 620, 272, 640, "/FT /Tx /T (total) /Ff 1 /V (10) /AP << /N 7 0 R >>"),
	testpdf.ValueAppearance(),
).Build()

func names(fields []docform.Field) []string {
	all := make([]string, len(fields))
	for i, f := range fields {
		all[i] = f.Name
	}
	return all
}

func TestImport_Fields(t *testing.T) {
	b := newBench(t)
	content := b.create(fillable).Content

	// The read-only field stays a part of the page.
	if got := names(content.Fields); !slices.Equal(got, []string{"Your name", "sign"}) {
		t.Fatalf("fields = %v", got)
	}
	if len(content.Roles) != 1 {
		t.Fatalf("roles = %+v, want one", content.Roles)
	}
	name, sign := content.Fields[0], content.Fields[1]
	if name.ExternalName != "client.name" || name.Type != docform.TypeText || !name.Required || name.Default != "Ann" {
		t.Errorf("text field = %+v", name)
	}
	if sign.Type != docform.TypeSignature || !sign.Required || len(sign.Look.Methods) != 3 {
		t.Errorf("signature = %+v", sign)
	}
	for _, f := range content.Fields {
		if f.RoleID != content.Roles[0].ID || len(f.Places) != 1 || f.Places[0].PageID != content.Pages[0].ID {
			t.Errorf("field %s: role %s, places %+v", f.Name, f.RoleID, f.Places)
		}
	}
	if problems := content.CheckShape(); len(problems) > 0 {
		t.Errorf("the form cannot be stored: %+v", problems)
	}
}

func TestImport_FieldsOfChoices(t *testing.T) {
	b := newBench(t)
	content := b.create(testpdf.Choices().Build()).Content

	if problems := content.CheckShape(); len(problems) > 0 {
		t.Fatalf("the form cannot be stored: %+v", problems)
	}
	radio := content.Fields[0]
	if radio.Type != docform.TypeRadio || len(radio.Options) != 3 || radio.Places[1].OptionID != radio.Options[1].ID {
		t.Errorf("radio = %+v", radio)
	}
}

// Replacing the file does not double its fields, adding it again adds them again.
func TestImport_FieldsTwice(t *testing.T) {
	b := newBench(t)
	id := b.create(fillable).ID

	again := func(add bool, want int) {
		t.Helper()
		if _, err := b.importer.Import(t.Context(), org, id, upload(fillable), add); err != nil {
			t.Fatalf("import: %v", err)
		}
		content := b.template(id).Content
		if len(content.Fields) != want || len(content.Roles) != 1 {
			t.Errorf("add %v: %d fields, %d roles, want %d fields, 1 role", add, len(content.Fields), len(content.Roles), want)
		}
	}
	again(false, 2)
	again(true, 4)
	content := b.template(id).Content
	if content.Fields[2].Places[0].PageID != content.Pages[1].ID {
		t.Errorf("the fields of the second file are on page %s", content.Fields[2].Places[0].PageID)
	}
}

// The editor gets the fields with the pages and gives them to a signer itself.
func TestImport_FieldsOfAddedPages(t *testing.T) {
	b := newBench(t)
	id := b.create(onePage("", testpdf.File{})).ID

	pages, imported, _, err := b.importer.AddPages(t.Context(), org, id, upload(fillable))
	if err != nil {
		t.Fatalf("add pages: %v", err)
	}
	fields := imported.Fields
	if len(fields) != 2 || fields[0].RoleID != "" || fields[0].Places[0].PageID != pages[0].ID {
		t.Errorf("fields = %+v", fields)
	}
	if stored := b.template(id).Content; len(stored.Fields) != 0 {
		t.Errorf("the template has %d fields before its save", len(stored.Fields))
	}
}

func TestImport_TooManyFields(t *testing.T) {
	objects := make([]string, docform.MaxFields+1)
	for i := range objects {
		x, y := float64(20+i%10*55), float64(760-i/10*14)
		objects[i] = testpdf.Widget(x, y, x+50, y+10, fmt.Sprintf("/FT /Tx /T (f%d)", i))
	}
	b := newBench(t)
	template := newTemplate()
	report, err := b.importer.Create(t.Context(), org, template, upload(testpdf.AcroForm(testpdf.Page{W: 612, H: 792}, objects...).Build()))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if content := b.template(template.ID).Content; len(content.Fields) != 0 || len(content.Roles) != 0 {
		t.Errorf("%d fields, %d roles, want none", len(content.Fields), len(content.Roles))
	}
	if !slices.Contains(report.Warnings, warningFields) {
		t.Errorf("warnings = %v", report.Warnings)
	}
}

// LibreOffice writes empty appearances and leaves the drawing of the values to the viewer. A value that a field
// of the template takes over is not lost; one that stays a part of the page is.
func TestImport_FieldsWithoutAppearance(t *testing.T) {
	blank := func(entries string) []byte {
		return testpdf.Form(testpdf.Field{Entries: entries, Appearance: "/Tx BMC EMC"}).Build()
	}
	b := newBench(t)

	content := b.create(blank("/FT /Tx /T (name) /V (Ann)")).Content
	if len(content.Fields) != 1 || content.Fields[0].Default != "Ann" {
		t.Fatalf("fields = %+v, want one with the value", content.Fields)
	}

	for name, data := range map[string][]byte{
		"read-only":                   blank("/FT /Tx /T (name) /Ff 1 /V (Ann)"),
		"a text that is no choice":    blank("/FT /Ch /Ff 393216 /Opt [(a)] /T (name) /V (own)"),
		"a value too long for fields": blank("/FT /Tx /T (name) /V (" + strings.Repeat("a", maxValue+1) + ")"),
	} {
		_, err := b.importer.Create(t.Context(), org, newTemplate(), upload(data))
		if status, code, _ := answerOf(t, err); status != 422 || code != "pdf_value_without_appearance" {
			t.Errorf("%s: %d %q (%v)", name, status, code, err)
		}
	}
}
