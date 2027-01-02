package page_test

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/digitorus/pdf"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// shapes are pages of every kind with one word, and the size that a person sees.
var shapes = map[string]struct {
	page testpdf.Page
	size engine.Size
}{
	"Letter":              {testpdf.Page{W: 612, H: 792}, engine.Size{W: 612, H: 792}},
	"A3":                  {testpdf.Page{W: 842, H: 1191}, engine.Size{W: 842, H: 1191}},
	"landscape":           {testpdf.Page{W: 792, H: 612}, engine.Size{W: 792, H: 612}},
	"rotation 90":         {testpdf.Page{W: 612, H: 792, Rotate: 90}, engine.Size{W: 792, H: 612}},
	"rotation 180":        {testpdf.Page{W: 612, H: 792, Rotate: 180}, engine.Size{W: 612, H: 792}},
	"rotation 270":        {testpdf.Page{W: 612, H: 792, Rotate: 270}, engine.Size{W: 792, H: 612}},
	"crop box":            {testpdf.Page{W: 612, H: 792, Crop: [4]float64{100, 50, 500, 700}}, engine.Size{W: 400, H: 650}},
	"crop box, rotated":   {testpdf.Page{W: 612, H: 792, Crop: [4]float64{100, 50, 500, 700}, Rotate: 90}, engine.Size{W: 650, H: 400}},
	"content out of line": {testpdf.Page{W: 612, H: 792, Extra: "/Contents [4 0 R 5 0 R]"}, engine.Size{W: 612, H: 792}},
}

func shape(p testpdf.Page) []byte {
	word := testpdf.Line(150, 500, "WORD")
	if strings.Contains(p.Extra, "/Contents") { // in two streams, the state of the first one is left open
		return testpdf.File{Pages: []testpdf.Page{p}, Objects: []string{testpdf.Stream("", "q 0.5 0 0 0.5 0 0 cm"), testpdf.Stream("", word)}}.Build()
	}
	p.Content = word
	return testpdf.Build(p)
}

// assertWords compares the words and their places with a tolerance of one point.
func assertWords(t *testing.T, got, want []testpdf.Word) {
	t.Helper()
	near := func(a, b float64) bool { return math.Abs(a-b) <= 1 }
	if len(got) != len(want) {
		t.Fatalf("words = %+v, want %+v", got, want)
	}
	for i, word := range want {
		if got[i].Page != word.Page || got[i].Text != word.Text || !near(got[i].X, word.X) || !near(got[i].Y, word.Y) ||
			!near(got[i].W, word.W) || !near(got[i].H, word.H) {
			t.Errorf("word = %+v, want %+v", got[i], word)
		}
	}
}

func normalize(t *testing.T, data []byte) []byte {
	t.Helper()
	clean, err := page.Normalize(t.Context(), testpdf.Engine(t), data)
	if err != nil {
		t.Fatal(err)
	}
	return clean
}

// The place of the word comes from poppler, which reads the original file without PDFium.
func TestNormalize_Sizes(t *testing.T) {
	for name, tc := range shapes {
		t.Run(name, func(t *testing.T) {
			data := shape(tc.page)
			clean := normalize(t, data)
			info, err := page.Inspect(t.Context(), testpdf.Engine(t), clean)
			if err != nil || len(info.Pages) != 1 || info.Pages[0] != tc.size {
				t.Errorf("pages = %v, %v, want one of %v", info.Pages, err, tc.size)
			}
			want := testpdf.Words(t, data)
			if len(want) != 1 {
				t.Fatalf("the original has the words %+v, want one", want)
			}
			assertWords(t, testpdf.Words(t, clean), want)
		})
	}
}

// A page without a MediaBox is of letter size and its CropBox can only cut it. PDFium copies such a page with the
// CropBox as the MediaBox: the new page got the size of the CropBox, also one that is over the limit.
// The words are compared with those of a page that names the letter size: poppler ignores a CropBox that is larger
// than the page.
func TestNormalize_NoMediaBox(t *testing.T) {
	letter := shape(testpdf.Page{W: 612, H: 792, Crop: [4]float64{10, 20, 2000, 20_000}, Rotate: 90})
	clean := normalize(t, bytes.Replace(letter, []byte("/MediaBox"), []byte("/NoBox___"), 1))
	info, err := page.Inspect(t.Context(), testpdf.Engine(t), clean)
	if want := (engine.Size{W: 772, H: 602}); err != nil || len(info.Pages) != 1 || info.Pages[0] != want {
		t.Fatalf("pages = %v, %v, want one of %v", info.Pages, err, want)
	}
	want := testpdf.Words(t, normalize(t, letter))
	if len(want) != 1 {
		t.Fatalf("the page with a MediaBox has the words %+v, want one", want)
	}
	assertWords(t, testpdf.Words(t, clean), want)
}

func TestNormalize_KeepsFormValues(t *testing.T) {
	data := testpdf.Form(testpdf.Field{Entries: "/FT /Tx /T (name) /V (JOHNVALUE)", Appearance: "BT /F1 12 Tf 2 5 Td (JOHNVALUE) Tj ET"}).Build()
	clean := normalize(t, data)
	if text := testpdf.Text(t, clean); !strings.Contains(text, "JOHNVALUE") {
		t.Errorf("text = %q, want JOHNVALUE", text)
	}
	info, err := page.Inspect(t.Context(), testpdf.Engine(t), clean)
	if err != nil || info.HasForm {
		t.Errorf("has a form = %t, %v, want none", info.HasForm, err)
	}
}

// What a viewer hides must not appear, and what it shows must not get lost. The font of the page itself comes
// from the page tree: PDFium drops it when it flattens such a page in place.
func TestNormalize_HiddenAnnotation(t *testing.T) {
	note := func(text, flags string) testpdf.Field {
		return testpdf.Field{Entries: "/Subtype /FreeText /F " + flags, Appearance: "BT /F1 12 Tf 2 5 Td (" + text + ") Tj ET"}
	}
	unknown := testpdf.Field{Entries: "/Subtype /Strange /F 1", Appearance: "BT /F1 12 Tf 2 5 Td (UNKNOWN) Tj ET"}
	f := testpdf.Form(
		note("SHOWN", "0"), note("PRINTED", "4"), note("STANDARD", "1"),
		note("HIDDEN", "2"), note("NOVIEW", "32"), note("PRINTONLY", "36"), unknown,
	)
	f.Pages[0].Content = testpdf.Line(72, 750, "BODY")
	got := strings.Fields(testpdf.Text(t, normalize(t, f.Build())))
	if want := "BODY SHOWN PRINTED STANDARD"; strings.Join(got, " ") != want {
		t.Errorf("words = %v, want %s", got, want)
	}
}

func TestNormalize_RemovesActive(t *testing.T) {
	f := testpdf.Form(
		testpdf.Field{Entries: "/FT /Tx /T (name) /V (JOHN) /AA << /F " + script + " >>", Appearance: shownValue},
		testpdf.Field{Entries: "/Subtype /Link /A << /S /Launch /F (run.exe) >>"},
		testpdf.Field{Entries: "/Subtype /Link /A << /S /URI /URI (https://example.com) >>"},
	)
	f.Objects = append(f.Objects, testpdf.Stream("/Type /EmbeddedFile", "attached")) // the object 8
	f.Catalog += " /OpenAction " + script + " /AA << /WC " + script + " >>" +
		" /Names << /JavaScript << /Names [(a) " + script + "] >> /EmbeddedFiles << /Names [(a) << /Type /Filespec /F (a.txt) /EF << /F 8 0 R >> >>] >> >>"
	f.Pages[0].Extra += " /AA << /O " + script + " >>"
	f.Trailer = "/Info << /Title (secret) /Author (secret) >>"
	data := f.Build()

	active := []string{
		"OpenAction", "JavaScript", "JS", "Launch", "AA", "EmbeddedFiles", "EmbeddedFile", "URI", "Annots", "AcroForm", "Title", "Author",
	}
	before, after := names(t, data), names(t, normalize(t, data))
	for _, name := range active {
		if !before[name] {
			t.Errorf("the search does not find /%s in the original", name)
		}
		if after[name] {
			t.Errorf("/%s is still in the file", name)
		}
	}
}

// names are the keys and names of all objects, also of those inside object streams.
func names(t *testing.T, data []byte) map[string]bool {
	t.Helper()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	var walk func(v pdf.Value)
	walk = func(v pdf.Value) {
		var children []pdf.Value
		switch v.Kind() {
		case pdf.Name:
			found[v.Name()] = true
		case pdf.Array:
			for i := range v.Len() {
				children = append(children, v.Index(i))
			}
		case pdf.Dict, pdf.Stream:
			for _, key := range v.Keys() {
				found[key] = true
				children = append(children, v.Key(key))
			}
		}
		for _, child := range children {
			if child.GetPtr() == v.GetPtr() { // an object of its own has its own turn
				walk(child)
			}
		}
	}
	walk(r.Trailer())
	walk(r.Trailer().Key("Info"))
	for id := range r.Xref() {
		if object, err := r.GetObject(uint32(id)); err == nil {
			walk(object)
		}
	}
	return found
}
