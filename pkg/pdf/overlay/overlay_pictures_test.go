package overlay

import (
	"image"
	"math/rand/v2"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

func TestOverlay_KeepsProportions(t *testing.T) {
	near := func(a, b int) bool { return max(a, b)-min(a, b) <= 2 }
	for name, tc := range map[string]struct {
		picture string
		showID  bool
		want    image.Rectangle
	}{
		"wide":        {blue(t, 200, 50), false, image.Rect(100, 188, 200, 213)},
		"high":        {blue(t, 50, 200), false, image.Rect(138, 150, 163, 250)},
		"with number": {blue(t, 100, 100), true, image.Rect(105, 150, 195, 240)},
	} {
		t.Run(name, func(t *testing.T) {
			place := at(100, 150, 100, 100)
			pdf, _ := render(t, on(map[string]any{"f": tc.picture, "f" + docform.SignatureIDSuffix: "SIG-12AB34CD"}, docform.Field{
				ID: "f", Type: docform.TypeSignature, Look: docform.Look{ShowID: tc.showID}, Places: []docform.Place{place},
			}))
			words := testpdf.Words(t, pdf)
			area := rectOf(place, letter)
			if tc.showID {
				if len(words) != 1 || words[0].Text != "SIG-12AB34CD" || !area.holds(words[0]) || words[0].Y < 239 {
					t.Fatalf("words = %+v, want the number below the picture and inside the place", words)
				}
				area.h = words[0].Y - area.y
			} else if len(words) != 0 {
				t.Errorf("words = %+v, want none", words)
			}
			got := ink(photo(t, pdf, 0), area)
			if !near(got.Min.X, tc.want.Min.X) || !near(got.Min.Y, tc.want.Min.Y) || !near(got.Max.X, tc.want.Max.X) || !near(got.Max.Y, tc.want.Max.Y) {
				t.Errorf("picture = %v, want %v", got, tc.want)
			}
		})
	}
}

// The pages keep their order. What is on one page is not copied into the others.
func TestOverlay_Pages(t *testing.T) {
	noise := image.NewNRGBA(image.Rect(0, 0, 300, 300))
	random := rand.New(rand.NewPCG(1, 2))
	for i := range noise.Pix {
		noise.Pix[i] = byte(random.Uint32())
	}
	picture := dataURL(t, noise)
	in := Input{Pages: map[string][]byte{}, Values: map[string]any{"f": picture}}
	want := ""
	for i := range 10 {
		id := string(rune('a' + i))
		in.Form.Pages = append(in.Form.Pages, docform.Page{ID: id})
		in.Pages[id] = testpdf.Build(testpdf.Page{W: letter.W, H: letter.H, Content: testpdf.Line(72, 700, id)})
		want += id
	}
	place := at(100, 200, 200, 200)
	place.PageID = "c"
	in.Form.Fields = []docform.Field{{ID: "f", Type: docform.TypeSignature, Places: []docform.Place{place}}}

	pdf, _ := render(t, in)
	if got := unspaced(testpdf.Text(t, pdf)); got != want {
		t.Errorf("pages = %q, want %q", got, want)
	}
	if len(pdf) > 2*len(picture) {
		t.Errorf("the file has %d bytes, the picture %d", len(pdf), len(picture))
	}
	for i := range 10 {
		if hasPicture := !ink(photo(t, pdf, i), rectOf(place, letter)).Empty(); hasPicture != (i == 2) {
			t.Errorf("page %d: picture = %t", i+1, hasPicture)
		}
	}
}
