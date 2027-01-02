package overlay

import (
	"bytes"
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

func TestOverlay_AllTypes(t *testing.T) {
	colors := []docform.Option{{ID: "r", Label: "Red"}, {ID: "b", Label: "Blue"}}
	picture := blue(t, 80, 40)
	fields := []struct {
		field docform.Field
		value any
		text  string // empty for a drawing
	}{
		{docform.Field{Type: docform.TypeText}, "Ann Lee", "Ann Lee"},
		{docform.Field{Type: docform.TypeNumber, Look: docform.Look{Format: "comma"}}, float64(1234567.5), "1,234,567.5"},
		{docform.Field{Type: docform.TypeSignature}, picture, ""},
		{docform.Field{Type: docform.TypeInitials}, picture, ""},
		{docform.Field{Type: docform.TypeDate, Look: docform.Look{Format: "D MMM YYYY"}}, "2026-12-30", "30 Dec 2026"},
		{docform.Field{Type: docform.TypeImage}, picture, ""},
		{docform.Field{Type: docform.TypeFile}, "scan.pdf", "scan.pdf"},
		{docform.Field{Type: docform.TypeCheckbox}, true, ""},
		{docform.Field{Type: docform.TypeRadio, Options: colors, Places: []docform.Place{{OptionID: "b"}}}, "Blue", ""},
		{docform.Field{Type: docform.TypeSelect, Options: colors}, "Blue", "Blue"},
		{docform.Field{Type: docform.TypeMultiple, Options: colors}, []any{"Red", "Blue"}, "Red, Blue"},
		{docform.Field{Type: docform.TypeCells, Places: []docform.Place{{Cells: 4}}}, "AB12", "AB12"},
		{docform.Field{Type: docform.TypeStamp}, picture, ""},
		{docform.Field{Type: docform.TypePhone}, "+15550100", "+15550100"},
	}

	for name, source := range map[string]testpdf.Page{
		"letter":    {W: 612, H: 792},
		"a4":        {W: 595.28, H: 841.89},
		"landscape": {W: 841.89, H: 595.28},
		"rotated":   {W: 612, H: 792, Rotate: 90},
	} {
		t.Run(name, func(t *testing.T) {
			file, size := visible(t, source)
			in := Input{
				Form:  docform.Form{Pages: []docform.Page{{ID: "p"}}},
				Pages: map[string][]byte{"p": file}, Values: map[string]any{},
			}
			for i, f := range fields {
				place := docform.Place{}
				if len(f.field.Places) > 0 {
					place = f.field.Places[0]
				}
				place.PageID, place.X, place.Y, place.W, place.H = "p", 0.1+0.45*float64(i%2), 0.05+0.12*float64(i/2), 0.35, 0.08
				f.field.ID, f.field.Places = f.field.Type, []docform.Place{place}
				in.Form.Fields = append(in.Form.Fields, f.field)
				in.Values[f.field.ID] = f.value
			}
			pdf, missing := render(t, in)
			if missing != "" {
				t.Errorf("missing = %q", missing)
			}

			words, img := testpdf.Words(t, pdf), photo(t, pdf, 0)
			inside := 0
			for i, f := range fields {
				place := rectOf(in.Form.Fields[i].Places[0], size)
				if got := textOf(words, place); got != unspaced(f.text) {
					t.Errorf("%s: text = %q, want %q", f.field.Type, got, f.text)
				}
				inside += len(textOf(words, place))
				drawn := ink(img, place)
				if drawn.Empty() {
					t.Errorf("%s: nothing is drawn in its place", f.field.Type)
				}
				// Everything stands in the middle of the height.
				if middle := float64(drawn.Min.Y+drawn.Max.Y) / 2; math.Abs(middle-place.y-place.h/2) > 4 {
					t.Errorf("%s: the middle is at %g, want %g", f.field.Type, middle, place.y+place.h/2)
				}
			}
			all := 0
			for _, w := range words {
				all += len(w.Text)
			}
			if all != inside {
				t.Errorf("%d bytes of text, %d of them in the places", all, inside)
			}
		})
	}
}

func TestOverlay_Marks(t *testing.T) {
	options := []docform.Option{{ID: "r", Label: "Red"}, {ID: "b", Label: "Blue"}}
	red, blue := at(100, 100, 20, 20), at(200, 100, 20, 20)
	red.OptionID, blue.OptionID = "r", "b"
	for name, tc := range map[string]struct {
		kind  string
		value any
		want  [2]bool
	}{
		"radio":    {docform.TypeRadio, "Blue", [2]bool{false, true}},
		"multiple": {docform.TypeMultiple, []any{"Red", "Blue"}, [2]bool{true, true}},
		"none":     {docform.TypeMultiple, []any{}, [2]bool{}},
		"unticked": {docform.TypeCheckbox, false, [2]bool{}},
		"ticked":   {docform.TypeCheckbox, true, [2]bool{true, true}},
	} {
		t.Run(name, func(t *testing.T) {
			pdf, _ := render(t, on(map[string]any{"f": tc.value}, docform.Field{
				ID: "f", Type: tc.kind, Options: options, Places: []docform.Place{red, blue},
			}))
			img := photo(t, pdf, 0)
			got := [2]bool{!ink(img, rectOf(red, letter)).Empty(), !ink(img, rectOf(blue, letter)).Empty()}
			if got != tc.want {
				t.Errorf("marks = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOverlay_LongText(t *testing.T) {
	text := strings.TrimSpace(strings.Repeat("The quick brown fox jumps over the lazy dog. ", 45))[:2000]
	for name, tc := range map[string]struct {
		value string
		place docform.Place
	}{
		"word":        {strings.Repeat("Ab3", 50), at(100, 100, 180, 50)},
		"sentences":   {text, at(60, 200, 480, 300)},
		"line breaks": {"first\nsecond\r\n\r\nthird", at(100, 100, 180, 60)},
	} {
		t.Run(name, func(t *testing.T) {
			in := on(map[string]any{"f": tc.value}, docform.Field{ID: "f", Type: docform.TypeText, Places: []docform.Place{tc.place}})
			pdf, _ := render(t, in)
			words := testpdf.Words(t, pdf)
			for _, w := range words {
				if !rectOf(tc.place, letter).holds(w) {
					t.Errorf("%q leaves the place: %+v", w.Text, w)
				}
			}
			if got, want := textOf(words, rectOf(tc.place, letter)), unspaced(tc.value); got != want {
				t.Errorf("text = %q\nwant %q", got, want)
			}
		})
	}
}

func TestOverlay_Styles(t *testing.T) {
	var fields []docform.Field
	values := map[string]any{}
	for i, look := range []docform.Look{
		{Size: 20},
		{Size: 20, Style: "bold"},
		{Size: 20, Style: "italic"},
		{Size: 20, Style: "bold_italic"},
		{Size: 20, Color: "#FF0000", Align: "center"},
		{Color: "red", Align: "right"},
	} {
		id := string(rune('a' + i))
		fields = append(fields, docform.Field{ID: id, Type: docform.TypeText, Look: look, Places: []docform.Place{at(100, 100+50*float64(i), 200, 40)}})
		values[id] = "Styles"
	}
	pdf, _ := render(t, on(values, fields...))
	words, img := testpdf.Words(t, pdf), photo(t, pdf, 0)
	if len(words) != len(fields) {
		t.Fatalf("words = %+v", words)
	}
	slices.SortFunc(words, func(a, b testpdf.Word) int { return int(a.Y - b.Y) })

	close := func(a, b float64) bool { return math.Abs(a-b) <= 1 }
	for i, w := range words {
		want := 100 + padding
		switch fields[i].Look.Align {
		case "center":
			want = 200 - w.W/2
		case "right":
			want = 300 - padding - w.W
		}
		if !close(w.X, want) {
			t.Errorf("%+v: starts at %g, want %g", fields[i].Look, w.X, want)
		}
	}
	if ratio := words[0].H / words[5].H; ratio < 1.9 || ratio > 2.1 {
		t.Errorf("20 points are %g times as high as the default size", ratio)
	}

	// Bold letters are wider, italic ones are not.
	if !close(words[0].W, words[2].W) || !close(words[1].W, words[3].W) || words[1].W < words[0].W+2 {
		t.Errorf("widths = %g, %g, %g, %g, want the second and the last larger", words[0].W, words[1].W, words[2].W, words[3].W)
	}
	for i, isItalic := range []bool{false, false, true, true} {
		layer, err := drawLayer(on(values, fields[i]), "p", letter, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if upright := bytes.Contains(layer, []byte("/ItalicAngle 0\n")); upright == isItalic {
			t.Errorf("%+v: italic = %t", fields[i].Look, !upright)
		}
	}

	isRed := func(i int) bool {
		for y := range 40 {
			for x := range 200 {
				if r, g, _, _ := img.At(100+x, 100+50*i+y).RGBA(); int(r>>8)-int(g>>8) > 60 {
					return true
				}
			}
		}
		return false
	}
	if !isRed(4) || isRed(5) {
		t.Errorf("red = %t, an unknown color = %t, want only the first in red", isRed(4), isRed(5))
	}
}

func TestOverlay_MissingGlyph(t *testing.T) {
	pdf, missing := render(t, on(map[string]any{"f": "Ann 漢字漢 Ж"}, docform.Field{
		ID: "f", Type: docform.TypeText, Places: []docform.Place{at(100, 100, 200, 40)},
	}))
	if missing != "漢字" {
		t.Errorf("missing = %q, want each character once", missing)
	}
	if got := unspaced(testpdf.Text(t, pdf)); got != "Ann□□□Ж" {
		t.Errorf("text = %q, want frames", got)
	}
}

func TestOverlay_SystemFontsIgnored(t *testing.T) {
	in := on(map[string]any{"f": "Ann Lee"}, docform.Field{ID: "f", Type: docform.TypeText, Places: []docform.Place{at(100, 100, 200, 40)}})
	usual, _ := render(t, in)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("FIRMISTO_DATA_DIR", t.TempDir())
	bare, _ := render(t, in)

	if a, b := testpdf.Words(t, usual), testpdf.Words(t, bare); !slices.Equal(a, b) {
		t.Errorf("words = %+v, want %+v", b, a)
	}
	a, b := photo(t, usual, 0), photo(t, bare, 0)
	if !bytes.Equal(a.(*image.YCbCr).Y, b.(*image.YCbCr).Y) {
		t.Error("the pages look different")
	}
}

func TestOverlay_NoFile(t *testing.T) {
	in := on(nil)
	delete(in.Pages, "p")
	if _, _, err := Render(t.Context(), testpdf.Engine(t), in); err == nil {
		t.Error("no error for a page without a file")
	}
}
