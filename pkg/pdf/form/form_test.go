package form_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/form"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

var letter = testpdf.Page{W: 612, H: 792}

func fields(t *testing.T, file testpdf.File) []form.Field {
	t.Helper()

	got, _, err := form.Fields(t.Context(), testpdf.Engine(t), file.Build())
	if err != nil {
		t.Fatalf("fields: %v", err)
	}
	return got
}

// inPoints is the place in points of a page of that size.
func inPoints(box engine.Box, w, h float64) [4]float64 {
	return [4]float64{box.X * w, box.Y * h, box.W * w, box.H * h}
}

func TestFields_Places(t *testing.T) {
	widget := testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (name)")
	tests := map[string]struct {
		page testpdf.Page
		w, h float64    // of the page as it is seen
		want [4]float64 // x, y, w, h in points from the top left corner
	}{
		"letter":  {letter, 612, 792, [4]float64{72, 72, 200, 20}},
		"a4":      {testpdf.Page{W: 595.28, H: 841.89}, 595.28, 841.89, [4]float64{72, 121.89, 200, 20}},
		"rotated": {testpdf.Page{W: 612, H: 792, Rotate: 90}, 792, 612, [4]float64{700, 72, 20, 200}},
		"cropped": {testpdf.Page{W: 612, H: 792, Crop: [4]float64{22, 40, 522, 740}}, 500, 700, [4]float64{50, 20, 200, 20}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := fields(t, testpdf.AcroForm(tt.page, widget))
			if len(got) != 1 || got[0].Name != "name" || got[0].Type != form.Text || len(got[0].Places) != 1 {
				t.Fatalf("fields = %+v, want one text called name", got)
			}
			place := got[0].Places[0]
			if place.Page != 0 {
				t.Errorf("page = %d, want 0", place.Page)
			}
			for i, have := range inPoints(place.Rect, tt.w, tt.h) {
				if math.Abs(have-tt.want[i]) > 1 {
					t.Errorf("place = %v, want %v within 1 point", inPoints(place.Rect, tt.w, tt.h), tt.want)
					break
				}
			}
		})
	}
}

func TestFields_NestedNames(t *testing.T) {
	got := fields(t, testpdf.AcroForm(letter,
		"<< /T (a) /Kids [5 0 R] >>",
		"<< /T (b) /Parent 4 0 R /Kids [6 0 R] >>",
		testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (c) /Parent 5 0 R /TU (Your city) /Ff 2 /V (Bonn)"),
	))
	if len(got) != 1 {
		t.Fatalf("%d fields, want 1", len(got))
	}
	f := got[0]
	if f.Name != "a.b.c" || f.Label != "Your city" || !f.Required || f.ReadOnly || f.Value != "Bonn" {
		t.Errorf("field = %+v", f)
	}
}

func TestFields_Choices(t *testing.T) {
	got := fields(t, testpdf.Choices())
	if len(got) != 3 {
		t.Fatalf("fields = %+v, want 3", got)
	}
	radio, city, days := got[0], got[1], got[2]
	if radio.Type != form.Radio || radio.Name != "size" || len(radio.Places) != 3 {
		t.Errorf("radio = %+v, want one field with three places", radio)
	}
	if fmt.Sprint(radio.Options) != "[small medium large]" || radio.Places[2].Option != 2 || radio.Value != nil {
		t.Errorf("radio options %v, places %+v, value %v", radio.Options, radio.Places, radio.Value)
	}
	if city.Type != form.Select || fmt.Sprint(city.Options) != "[Bonn Kiel]" || city.Value != "Kiel" {
		t.Errorf("drop-down = %+v", city)
	}
	if days.Type != form.Multiple || fmt.Sprint(days.Value) != "[Mon Wed]" {
		t.Errorf("list box = %+v", days)
	}
}

func TestFields_Types(t *testing.T) {
	check := "/AP << /N << /Yes 9 0 R /Off 9 0 R >> >>"
	got := fields(t, testpdf.AcroForm(letter,
		testpdf.Widget(72, 700, 84, 712, "/FT /Btn /T (agree) /V /Yes /AS /Yes "+check),
		testpdf.Widget(72, 660, 272, 680, "/FT /Sig /T (sign)"),
		testpdf.Widget(72, 620, 272, 640, "/FT /Btn /Ff 65536 /T (print)"),            // a push button
		testpdf.Widget(72, 580, 272, 600, "/FT /Tx /T (hidden) /F 2"),                 // not shown
		testpdf.Widget(72, 540, 272, 560, "/FT /Tx /T (code) /Ff 16777216 /MaxLen 6"), // comb
		testpdf.Stream("/Type /XObject /Subtype /Form /BBox [0 0 12 12]", ""),
		testpdf.Widget(900, 900, 950, 950, "/FT /Tx /T (outside)"),
		testpdf.Widget(72, 500, 272, 520, "/FT /Tx /T (total) /Ff 1 /V (10)"),
	))
	want := []string{"agree checkbox true", "sign signature <nil>", "code cells <nil>", "total text 10"}
	if len(got) != len(want) {
		t.Fatalf("fields = %+v, want %v", got, want)
	}
	for i, f := range got {
		if have := fmt.Sprintf("%s %s %v", f.Name, f.Type, f.Value); have != want[i] {
			t.Errorf("field %d = %q, want %q", i, have, want[i])
		}
	}
	if got[2].Cells != 6 || !got[3].ReadOnly {
		t.Errorf("cells = %d, read only = %v", got[2].Cells, got[3].ReadOnly)
	}
}

// A field that shows something without holding a value stays a part of its page, and the caller is told.
// A read-only one stays too, as every read-only field does.
func TestFields_LeftOnPage(t *testing.T) {
	for entries, want := range map[string]bool{"": true, "/Ff 1": false} {
		file := testpdf.Form(testpdf.Field{
			Entries: "/FT /Tx /T (hint) " + entries, Appearance: "/Tx BMC BT /F1 12 Tf 2 5 Td (Your name) Tj ET EMC",
		})

		got, left, err := form.Fields(t.Context(), testpdf.Engine(t), file.Build())

		if err != nil || len(got) != 0 || left != want {
			t.Errorf("%q: %d fields, left %v, %v, want none and left %v", entries, len(got), left, err, want)
		}
	}
}

// A widget that the form does not list is known only after the page is loaded. It is read all the same, in
// its place among the others.
func TestFields_NotListed(t *testing.T) {
	file := testpdf.AcroForm(letter,
		testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (orphan) /V (Bonn)"),
		testpdf.Widget(72, 660, 272, 680, "/FT /Tx /T (listed)"),
		testpdf.Widget(72, 620, 84, 632, "/FT /Btn /T (agree) /V /Yes"),
	)
	file.Catalog = "/AcroForm << /Fields [5 0 R] >>"

	var have []string
	for _, f := range fields(t, file) {
		have = append(have, fmt.Sprintf("%s %s %v", f.Name, f.Type, f.Value))
	}
	if want := "[orphan text Bonn listed text <nil> agree checkbox true]"; fmt.Sprint(have) != want {
		t.Errorf("fields = %v, want %s", have, want)
	}
}

// A form of 2 000 fields is read within the time that the engine has for a file.
func TestFields_Many(t *testing.T) {
	objects := make([]string, 2000)
	for i := range objects {
		x, y := float64(20+i%10*55), float64(760-i/10*3)
		objects[i] = testpdf.Widget(x, y, x+50, y+2, fmt.Sprintf("/FT /Tx /T (f%d)", i))
	}
	if got := fields(t, testpdf.AcroForm(letter, objects...)); len(got) != len(objects) {
		t.Errorf("%d fields, want %d", len(got), len(objects))
	}
}

// listBoxes are n list boxes without an appearance that share one list of 200,000 characters, and then flat
// ones of no size. PDFium needs 0.4 s to draw one of them on a fast machine.
func listBoxes(n, flat int) testpdf.File {
	choice := "(" + strings.Repeat("x", 100_000) + ")"
	objects := []string{"[" + strings.Repeat(choice+" ", 2) + "]"}
	for i := range n {
		objects = append(objects, testpdf.Widget(72, float64(10+i*15), 272, float64(20+i*15),
			fmt.Sprintf("/FT /Ch /T (f%d) /Opt 4 0 R", i)))
	}
	for i := range flat {
		objects = append(objects, testpdf.Widget(72, 5, 72, 5, fmt.Sprintf("/FT /Ch /T (flat%d) /Opt 4 0 R", i)))
	}
	return testpdf.AcroForm(letter, objects...)
}

// readFast reads the fields, which takes a second or so if PDFium draws nothing, and far more if it does.
func readFast(t *testing.T, file testpdf.File) ([]form.Field, error) {
	t.Helper()

	data, e := file.Build(), testpdf.Engine(t)
	start := time.Now()
	got, _, err := form.Fields(t.Context(), e, data)
	if taken := time.Since(start); taken > 20*time.Second {
		t.Errorf("took %v, the widgets were drawn", taken)
	}
	return got, err
}

// Many widgets that share one long list would each get their own copy of it. PDFium draws them before it
// could be asked for them, in a file with NeedAppearances whatever they have.
func TestFields_TooMuchText(t *testing.T) {
	for name, entry := range map[string]string{"as it is": "", "NeedAppearances": "/NeedAppearances true "} {
		t.Run(name, func(t *testing.T) {
			file := listBoxes(60, 0)
			file.Catalog = strings.Replace(file.Catalog, "<< ", "<< "+entry, 1)

			if _, err := readFast(t, file); err != engine.ErrTooManyFields {
				t.Errorf("err = %v, want ErrTooManyFields", err)
			}
		})
	}
}

// A file within the limits has no widget drawn, also not one of no size, which takes no appearance as it is.
func TestFields_NothingDrawn(t *testing.T) {
	got, err := readFast(t, listBoxes(20, 80))

	if err != nil || len(got) != 20 {
		t.Errorf("%d fields, %v, want 20", len(got), err)
	}
}

// A button without an appearance is read from its entries.
func TestFields_ButtonsWithoutAppearance(t *testing.T) {
	got := fields(t, testpdf.AcroForm(letter,
		testpdf.Widget(72, 700, 84, 712, "/FT /Btn /T (agree) /V /Yes"),
		"<< /FT /Btn /T (size) /Ff 49152 /Opt [(Small) (Large)] /V /1 /Kids [6 0 R 7 0 R] >>",
		testpdf.Widget(72, 660, 84, 672, "/Parent 5 0 R /AS /Off"),
		testpdf.Widget(100, 660, 112, 672, "/Parent 5 0 R /AS /1"),
	))
	if len(got) != 2 || got[0].Value != true || fmt.Sprint(got[1].Options) != "[Small Large]" || got[1].Value != "Large" {
		t.Errorf("fields = %+v, want a ticked box and the second of two choices", got)
	}
}

// What a widget shows and a field of a template would not hold stays on the page: a value typed into a
// drop-down, a first answer of a list that is none of its choices, and a text without a value.
func TestFields_ShownWithoutAValue(t *testing.T) {
	const shown = "/AP << /N 10 0 R >> " // the objects after the six widgets
	got := fields(t, testpdf.AcroForm(letter,
		testpdf.Widget(72, 700, 272, 720, "/FT /Ch /T (typed) /Ff 393216 /Opt [(Bonn) (Kiel)] /V (Paris) "+shown),
		testpdf.Widget(72, 660, 272, 680, "/FT /Ch /T (days) /Ff 2097152 /Opt [(Mon) (Tue)] /V (Sun) "+shown),
		testpdf.Widget(72, 620, 272, 640, "/FT /Tx /T (drawn) "+shown),
		testpdf.Widget(72, 580, 272, 600, "/FT /Tx /T (empty) /AP << /N 11 0 R >>"),
		testpdf.Widget(72, 540, 272, 560, "/FT /Ch /T (open) /Ff 393216 /Opt [(Bonn) (Kiel)]"),
		testpdf.Widget(72, 480, 272, 530, "/FT /Ch /T (box) /Opt [(Bonn) (Kiel)] "+shown),
		testpdf.ValueAppearance(),
		testpdf.Stream("/Type /XObject /Subtype /Form /BBox [0 0 200 20]", "/Tx BMC EMC"),
	))
	var names []string
	for _, f := range got {
		names = append(names, f.Name)
	}
	if fmt.Sprint(names) != "[empty open box]" {
		t.Errorf("fields = %v, want only those that show nothing of their own", names)
	}
}
