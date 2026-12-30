package page_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/pdf/page"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// letterBox is what testpdf writes for a page of 612 x 792 points.
const letterBox = "/MediaBox [0 0 612 792]"

// boxes are pages whose boxes do not say directly what a person sees: left, bottom, right and top of that.
var boxes = map[string]struct {
	entries string // instead of letterBox
	seen    [4]float64
}{
	"no MediaBox, CropBox over the limit":      {"/CropBox [10 20 110 8888888]", [4]float64{10, 20, 110, 792}},
	"CropBox over the limit":                   {letterBox + " /CropBox [10 20 110 8888888]", [4]float64{10, 20, 110, 792}},
	"CropBox larger than the MediaBox":         {letterBox + " /CropBox [-50 -60 700 900]", [4]float64{0, 0, 612, 792}},
	"CropBox that goes over one corner":        {letterBox + " /CropBox [50 100 700 900]", [4]float64{50, 100, 612, 792}},
	"empty CropBox, MediaBox not at 0, 0":      {"/MediaBox [50 100 662 892] /CropBox [0 0 0 0]", [4]float64{50, 100, 662, 892}},
	"no MediaBox, CropBox larger than a page":  {"/CropBox [-50 -60 700 900]", [4]float64{0, 0, 612, 792}},
	"the corners of the boxes are turned over": {"/MediaBox [612 792 0 0] /CropBox [500 750 50 100]", [4]float64{50, 100, 500, 750}},
}

// A page keeps the size that Inspect reports, and its content the place. PDFium writes the boxes of a page anew when
// it flattens annotations, also an empty list of them.
// The places come from a simple file with the same words, which poppler reads.
func TestNormalize_Boxes(t *testing.T) {
	note := testpdf.Form(testpdf.Field{Entries: "/Subtype /FreeText", Appearance: "BT /F1 12 Tf 2 5 Td (NOTE) Tj ET"})
	empty := testpdf.File{Pages: []testpdf.Page{{W: 612, H: 792, Extra: "/Annots []"}}}
	files := map[string]testpdf.File{"no annotations": {Pages: []testpdf.Page{{W: 612, H: 792}}}, "empty annotations": empty, "a note": note}
	for name, tc := range boxes {
		for kind, file := range files {
			for _, rotate := range []int{0, 90, 180, 270} {
				t.Run(fmt.Sprintf("%s, %s, rotation %d", name, kind, rotate), func(t *testing.T) {
					left, bottom, right, top := tc.seen[0], tc.seen[1], tc.seen[2], tc.seen[3]
					simple := testpdf.Page{W: right - left, H: top - bottom, Rotate: rotate, Content: testpdf.Line(72-left, 500-bottom, "ABC")}
					if kind == "a note" {
						simple.Content = testpdf.Line(74-left, 705-bottom, "NOTE") + simple.Content
					}
					p := file.Pages[0]
					p.Rotate, p.Content = rotate, testpdf.Line(72, 500, "ABC")
					file.Pages = []testpdf.Page{p}
					data := bytes.Replace(file.Build(), []byte(letterBox), []byte(tc.entries), 1)

					clean := normalize(t, data)
					size := engine.Size{W: simple.W, H: simple.H}
					if rotate%180 != 0 {
						size = engine.Size{W: simple.H, H: simple.W}
					}
					for of, data := range map[string][]byte{"the original": data, "the new file": clean} {
						info, err := page.Inspect(t.Context(), testpdf.Engine(t), data)
						if err != nil || len(info.Pages) != 1 || info.Pages[0] != size {
							t.Errorf("pages of %s = %v, %v, want one of %v", of, info.Pages, err, size)
						}
					}
					assertWords(t, testpdf.Words(t, clean), testpdf.Words(t, testpdf.Build(simple)))
				})
			}
		}
	}
}

// Nothing of such a page is visible: the new file would have a blank page of letter size in its place.
func TestInspect_NothingVisible(t *testing.T) {
	for name, entries := range map[string]string{
		"no MediaBox, CropBox beside the page": "/CropBox [1000 1000 1100 1100]",
		"CropBox beside the MediaBox":          letterBox + " /CropBox [1000 1000 1100 1100]",
		"CropBox at the edge of the MediaBox":  letterBox + " /CropBox [612 0 700 792]",
	} {
		t.Run(name, func(t *testing.T) {
			data := bytes.Replace(shape(testpdf.Page{W: 612, H: 792}), []byte(letterBox), []byte(entries), 1)
			if info, err := page.Inspect(t.Context(), testpdf.Engine(t), data); !errors.Is(err, engine.ErrDamaged) {
				t.Errorf("pages = %v, error = %v, want ErrDamaged", info.Pages, err)
			}
		})
	}
}
