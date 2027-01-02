package page_test

import (
	"errors"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

const script = "<< /S /JavaScript /JS (app.alert\\(1\\)) >>"

// drawing is a page that draws a form, the object 4, with more entries. objects are those from 5 on.
func drawing(entries string, objects ...string) []byte {
	form := testpdf.Stream("/Type /XObject /Subtype /Form /BBox [0 0 10 10] "+entries, "0 0 5 5 re f")
	return testpdf.File{
		Objects: append([]string{form}, objects...),
		Pages:   []testpdf.Page{{W: 612, H: 792, Extra: "/Resources << /XObject << /X 4 0 R >> >>", Content: "/X Do"}},
	}.Build()
}

// The resources of a page come along with everything that they refer to.
func TestNormalize_RefusesActive(t *testing.T) {
	for name, data := range map[string][]byte{
		"OpenAction":                drawing("/OpenAction 5 0 R", script),
		"AA":                        drawing("/AA << /O " + script + " >>"),
		"AA by reference":           drawing("/AA 5 0 R", "<< /O 6 0 R >>", script),
		"unknown key":               drawing("/PieceInfo << /X 5 0 R >>", script),
		"launch":                    drawing("/X [<< /S /Launch /F (run.exe) >>]"),
		"associated file":           drawing("/AF [5 0 R]", "<< /Type /Filespec /F (a.txt) /EF << /F 6 0 R >> >>", testpdf.Stream("/Type /EmbeddedFile", "attached")),
		"attached files":            drawing("/Names << /EmbeddedFiles << /Names [] >> >>"),
		"page of a file":            drawing("/Ref << /F (other.pdf) /Page 0 >>"),
		"data in a file":            drawing("/F (other.bin)"),
		"name with an escape":       drawing("/J#53 (app.alert)"),
		"script also as a font":     drawing("/PieceInfo << /X 5 0 R /Font 5 0 R >>", script),
		"script as a list of fonts": drawing("/Font " + script),
		"type by reference":         drawing("/X << /S 5 0 R /F (run.exe) >>", "/Launch"),
		"attached file also as a list of fonts": drawing("/Properties << /M << /MCAF [5 0 R] >> /N << /Font 5 0 R >> >>",
			"<< /Type /Filespec /F (a.txt) /EF << /F 6 0 R >> >>", testpdf.Stream("/Type /EmbeddedFile", "attached")),
		"the same without types": drawing("/Properties << /M << /MCAF [5 0 R] >> /N << /Font 5 0 R >> >>",
			"<< /UF 7 0 R /EF << /F 6 0 R >> >>", testpdf.Stream("", "attached"), "(a.txt)"),
		"the same behind another object": drawing("/Properties << /M << /MCAF 8 0 R >> /N << /Font 5 0 R >> >>",
			"<< /UF 7 0 R /EF << /F 6 0 R >> >>", testpdf.Stream("", "attached"), "(a.txt)", "9 0 R", "5 0 R"),
		"attached file as a list of fonts": drawing("/Font << /F (a.txt) /EF << /F 5 0 R >> >>", testpdf.Stream("", "attached")),
		"script as a font": testpdf.Build(testpdf.Page{
			W: 612, H: 792, Extra: "/Resources << /Font << /F1 3 0 R /F2 " + script + " >> >>", Content: testpdf.Line(72, 700, "TEXT"),
		}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := page.Normalize(t.Context(), testpdf.Engine(t), data); !errors.Is(err, engine.ErrActiveContent) {
				t.Errorf("error = %v, want ErrActiveContent", err)
			}
		})
	}
}

// The author of a file chooses the names of fonts and pictures.
func TestNormalize_KeepsNamesOfFonts(t *testing.T) {
	text := "BT /AA 12 Tf 72 700 Td (ONE) Tj /JS 12 Tf 0 -20 Td (TWO) Tj ET"
	for name, f := range map[string]testpdf.File{
		"in the page":  {Pages: []testpdf.Page{{W: 612, H: 792, Extra: "/Resources << /Font << /AA 3 0 R /JS 3 0 R >> >>", Content: text}}},
		"in an object": {Pages: []testpdf.Page{{W: 612, H: 792, Extra: "/Resources << /Font 4 0 R >>", Content: text}}, Objects: []string{"<< /AA 3 0 R /JS 3 0 R >>"}},
	} {
		t.Run(name, func(t *testing.T) { assertText(t, normalize(t, f.Build()), "ONE TWO") })
	}
}
