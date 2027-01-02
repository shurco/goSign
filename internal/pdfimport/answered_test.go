package pdfimport

import (
	"fmt"
	"os"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// These tests need no database.

// splitNames are the names of the fields that the file gives with options.
func splitNames(t *testing.T, i *Importer, file []byte, options Options) ([]string, error) {
	t.Helper()
	pictures, err := os.CreateTemp(t.TempDir(), "pictures")
	if err != nil {
		t.Fatal(err)
	}
	defer pictures.Close()
	c := newCollector(options, docform.MaxFields, nil)
	_, err = i.split(t.Context(), file, &album{file: pictures, left: maxPicturesSize}, c)
	var names []string
	for _, f := range c.fields {
		names = append(names, f.Name)
	}
	return names, err
}

// A document does not ask again what its file answers: such a field stays a part of the page.
func TestImport_BlankOnly(t *testing.T) {
	const (
		shown = " /AP << /N 10 0 R >>" // the object after the six widgets
		box   = " /AP << /N << /Yes 10 0 R /Off 10 0 R >> >>"
		list  = "/FT /Ch /Ff 131072 /Opt [(Bonn) (Kiel)] "
	)
	file := testpdf.AcroForm(testpdf.Page{W: 612, H: 792},
		testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (name) /V (Ann)"+shown),
		testpdf.Widget(72, 660, 272, 680, "/FT /Tx /T (city)"),
		testpdf.Widget(72, 620, 92, 640, "/FT /Btn /T (agreed) /V /Yes /AS /Yes"+box),
		testpdf.Widget(72, 580, 92, 600, "/FT /Btn /T (news) /V /Off /AS /Off"+box),
		testpdf.Widget(72, 540, 272, 560, list+"/T (from) /V (Kiel)"+shown),
		testpdf.Widget(72, 500, 272, 520, list+"/T (to)"),
		testpdf.ValueAppearance(),
	).Build()
	i := &Importer{engine: testpdf.Engine(t)}

	for want, options := range map[string]Options{
		"[city news to]":                  {Form: true, BlankOnly: true},
		"[name city agreed news from to]": {Form: true},
	} {
		got, err := splitNames(t, i, file, options)
		if err != nil || fmt.Sprint(got) != want {
			t.Errorf("%+v: %v, %v, want %s", options, got, err, want)
		}
	}
}

// A value that the file does not draw cannot stay on the page.
func TestImport_BlankOnlyUndrawn(t *testing.T) {
	file := testpdf.AcroForm(testpdf.Page{W: 612, H: 792}, testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (name) /V (Ann)")).Build()
	i := &Importer{engine: testpdf.Engine(t)}

	if got, err := splitNames(t, i, file, Options{Form: true}); err != nil || len(got) != 1 {
		t.Errorf("a template: %v, %v, want the field", got, err)
	}
	_, err := splitNames(t, i, file, Options{Form: true, BlankOnly: true})
	if err == nil {
		t.Fatal("a document: no error, and the value is gone")
	}
	if status, code, _ := answerOf(t, err); status != 422 || code != "pdf_value_without_appearance" {
		t.Errorf("a document: %d %q (%v)", status, code, err)
	}
}
