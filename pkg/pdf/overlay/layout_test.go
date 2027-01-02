package overlay

import (
	"errors"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// Fit says before the signature what Render would refuse after it.
func TestFit_SameAsRender(t *testing.T) {
	long := strings.Repeat("word ", 100)
	cells := func(place docform.Place, n int) docform.Place {
		place.Cells = n
		return place
	}
	for name, tc := range map[string]struct {
		field docform.Field
		value any
		fits  bool
	}{
		"short":               {docform.Field{Type: docform.TypeText, Places: []docform.Place{at(50, 50, 100, 20)}}, "Ann", true},
		"empty":               {docform.Field{Type: docform.TypeText, Places: []docform.Place{at(50, 50, 1, 1)}}, "", true},
		"long":                {docform.Field{Type: docform.TypeText, Places: []docform.Place{at(50, 50, 100, 20)}}, long, false},
		"long in a large one": {docform.Field{Type: docform.TypeText, Places: []docform.Place{at(50, 50, 500, 200)}}, long, true},
		"smaller type":        {docform.Field{Type: docform.TypeText, Look: docform.Look{Size: 40}, Places: []docform.Place{at(50, 50, 60, 12)}}, "Ann Lee", true},
		"type of the author":  {docform.Field{Type: docform.TypeText, Look: docform.Look{Size: 3}, Places: []docform.Place{at(50, 50, 60, 5)}}, "Ann Lee", true},
		"low":                 {docform.Field{Type: docform.TypeText, Places: []docform.Place{at(50, 50, 100, 5)}}, "Ann", false},
		"exact height":        {docform.Field{Type: docform.TypeText, Places: []docform.Place{at(50, 50, 100, 11.5)}}, "Ann", true},
		"narrow":              {docform.Field{Type: docform.TypeText, Places: []docform.Place{at(50, 50, 6, 100)}}, "W", false},
		"no size":             {docform.Field{Type: docform.TypeText, Places: []docform.Place{{X: 0.5, Y: 0.5}}}, "A", false},
		"second place":        {docform.Field{Type: docform.TypeText, Places: []docform.Place{at(50, 50, 200, 20), at(50, 90, 6, 6)}}, "Ann Lee", false},
		"another page":        {docform.Field{Type: docform.TypeText, Places: []docform.Place{{PageID: "gone"}}}, "Ann", true},
		"over the edge":       {docform.Field{Type: docform.TypeText, Places: []docform.Place{at(600, 50, 200, 20)}}, "Ann Lee", false},
		"choices":             {docform.Field{Type: docform.TypeMultiple, Places: []docform.Place{at(50, 50, 40, 8)}}, []any{"Red", "Blue", "Green"}, false},
		"number":              {docform.Field{Type: docform.TypeNumber, Look: docform.Look{Format: "usd"}, Places: []docform.Place{at(50, 50, 30, 8)}}, "1e30", false},
		"mark":                {docform.Field{Type: docform.TypeCheckbox, Places: []docform.Place{at(50, 50, 4, 4)}}, true, true},
		"picture":             {docform.Field{Type: docform.TypeSignature, Places: []docform.Place{at(50, 50, 4, 4)}}, blue(t, 100, 100), true},
		"cells":               {docform.Field{Type: docform.TypeCells, Places: []docform.Place{cells(at(50, 50, 20, 5), 4)}}, "WWWW", true},
		"too few cells":       {docform.Field{Type: docform.TypeCells, Places: []docform.Place{cells(at(50, 50, 80, 20), 4), cells(at(50, 90, 80, 20), 3)}}, "WWWW", false},
	} {
		t.Run(name, func(t *testing.T) {
			tc.field.ID = "f"
			in := on(map[string]any{"f": tc.value}, tc.field)
			faults := Fit(in.Form, map[string]engine.Size{"p": letter}, in.Values)
			_, _, err := Render(t.Context(), testpdf.Engine(t), in)
			if (faults["f"] == "") != tc.fits || len(faults) > 1 {
				t.Errorf("faults = %q, fits = %t", faults, tc.fits)
			}
			if (err == nil) != tc.fits || err != nil && !errors.Is(err, ErrNoRoom) {
				t.Errorf("render: %v, fits = %t", err, tc.fits)
			}
		})
	}
}
