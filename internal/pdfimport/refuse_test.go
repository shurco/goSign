package pdfimport

import (
	"context"
	"slices"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// onePage is a file with a Letter page and more in it.
func onePage(extra string, f testpdf.File) []byte {
	f.Pages = []testpdf.Page{{W: 612, H: 792, Extra: extra}}
	return f.Build()
}

func signedFile() []byte {
	const signature = "/FT /Sig /T (sig) /V << /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached /ByteRange [0 1 2 3] /Contents <3000> >>"
	return testpdf.Form(testpdf.Field{Entries: signature}).Build()
}

func TestImport_Rejects(t *testing.T) {
	b := newBench(t)
	templates, rows, onDisk := b.stored()

	script := "<< /S /JavaScript /JS (app.alert\\(1\\)) >>"
	damaged := testpdf.Stream("/Type /XObject /Subtype /Form /BBox [0 0 10 10] /Filter /ASCIIHexDecode", "30g30>")
	form := testpdf.Stream("/Type /XObject /Subtype /Form /BBox [0 0 10 10] /OpenAction 5 0 R", "0 0 5 5 re f")
	for name, tc := range map[string]struct {
		data []byte
		code string
	}{
		"encrypted": {onePage("", testpdf.File{Trailer: "/ID [<00> <00>] /Encrypt << /Filter /Adobe.PubSec /V 1 >>"}), "pdf_encrypted"},
		"signed":    {signedFile(), "pdf_signed"},
		"XFA":       {onePage("", testpdf.File{Catalog: "/AcroForm << /Fields [] /XFA 4 0 R >>", Objects: []string{testpdf.Stream("", "<xdp/>")}}), "pdf_xfa"},
		"damaged":   {[]byte("no PDF"), "pdf_damaged"},
		"empty":     {nil, "pdf_damaged"},
		"invisible": {testpdf.Build(testpdf.Page{W: 612, H: 792, Crop: [4]float64{0, 792, 612, 900}}), "pdf_damaged"},
		"damaged content": {testpdf.File{
			Objects: []string{damaged},
			Pages:   []testpdf.Page{{W: 612, H: 792, Extra: "/Resources << /XObject << /X 4 0 R >> >>", Content: "/X Do"}},
		}.Build(), "pdf_damaged"},
		"too large":  {make([]byte, engine.Defaults.MaxBytes+1), "pdf_too_large"},
		"501 pages":  {testpdf.Build(slices.Repeat([]testpdf.Page{{W: 100, H: 100}}, 501)...), "pdf_too_many_pages"},
		"lost value": {testpdf.Form(testpdf.Field{Entries: "/FT /Tx /T (name) /Ff 1 /V (JOHN)"}).Build(), "pdf_value_without_appearance"},
		"hidden layer": {onePage("", testpdf.File{
			Catalog: "/OCProperties << /OCGs [4 0 R] /D << /OFF [4 0 R] >> >>", Objects: []string{"<< /Type /OCG /Name (Note) >>"},
		}), "pdf_hidden_layers"},
		"active content": {testpdf.File{
			Objects: []string{form, script},
			Pages:   []testpdf.Page{{W: 612, H: 792, Extra: "/Resources << /XObject << /X 4 0 R >> >>", Content: "/X Do"}},
		}.Build(), "pdf_active_content"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := b.importer.Create(t.Context(), org, newTemplate(), upload(tc.data))
			status, code, data := answerOf(t, err)
			if status != 422 || code != tc.code {
				t.Errorf("answer = %d %q (%v), want 422 %q", status, code, err, tc.code)
			}
			if tc.code == "pdf_value_without_appearance" && data["field"] != "name" {
				t.Errorf("data = %v, want the name of the field", data)
			}
		})
	}

	if gotTemplates, gotRows, gotOnDisk := b.stored(); gotTemplates != templates || gotRows != rows || gotOnDisk != onDisk {
		t.Errorf("stored = %d templates, %d rows, %d files, want %d, %d, %d", gotTemplates, gotRows, gotOnDisk, templates, rows, onDisk)
	}
}

// The time of the request ends while the engine works on the file.
func TestImport_TimeLimit(t *testing.T) {
	b := newBench(t)
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()

	_, err := b.importer.read(ctx, upload(onePage("", testpdf.File{})), nil, newCollector(everything, 0, nil))
	if status, code, _ := answerOf(t, err); status != 422 || code != "pdf_damaged" {
		t.Errorf("answer = %d %q (%v), want 422 pdf_damaged", status, code, err)
	}
}

func TestImport_SignedUntouched(t *testing.T) {
	b := newBench(t)
	templates, rows, onDisk := b.stored()

	_, err := b.importer.Create(t.Context(), org, newTemplate(), upload(signedFile()))
	if _, code, _ := answerOf(t, err); code != "pdf_signed" {
		t.Errorf("code = %q, want pdf_signed", code)
	}
	if gotTemplates, gotRows, gotOnDisk := b.stored(); gotTemplates != templates || gotRows != rows || gotOnDisk != onDisk {
		t.Errorf("stored = %d templates, %d rows, %d files, want nothing new", gotTemplates, gotRows, gotOnDisk)
	}
}
