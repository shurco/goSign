package page_test

import (
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// PDFium makes one field of the widgets of a name and tells the value of the first one. A value of its own in
// another widget is lost without an appearance, also if a field of a template takes the widgets over.
func TestInspect_SecondValue(t *testing.T) {
	e := testpdf.Engine(t)
	taken := []engine.Annot{{Page: 0, Index: 0}, {Page: 0, Index: 1}}
	for name, tc := range map[string]struct {
		first, second, want string
		kept                []engine.Annot
	}{
		"two values, both taken over": {"/V (Ann)", "/V (Bob)", "n", taken},
		"the same value twice":        {"/V (Ann)", "/V (Ann)", "", taken},
		"only the first has one":      {"/V (Ann)", "", "", taken},
		"only the second has one":     {"", "/V (Bob)", "n", nil},
		"only the second, taken over": {"", "/V (Bob)", "n", taken},
	} {
		file := testpdf.AcroForm(testpdf.Page{W: 612, H: 792},
			testpdf.Widget(72, 700, 272, 720, "/FT /Tx /T (n) "+tc.first),
			testpdf.Widget(72, 600, 272, 620, "/FT /Tx /T (n) "+tc.second),
		).Build()

		info, err := page.Inspect(t.Context(), e, file, tc.kept...)

		if err != nil || info.LostValue != tc.want {
			t.Errorf("%s: lost %q, %v, want %q", name, info.LostValue, err, tc.want)
		}
	}
}
