package preview_test

import (
	"bytes"
	"errors"
	"flag"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/preview"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// To make the approved pictures again: go test ./pkg/pdf/preview -run TestPreview_MatchesPage -update
// Look at them before the commit.
var update = flag.Bool("update", false, "write the pictures in testdata")

// The encoder can change with a version of Go, so a pixel may be a little lighter or darker.
const (
	maxDifference = 64    // of the brightness of one pixel, from 0 to 255
	maxShare      = 0.005 // of the pixels that differ by more
)

func TestPreview_MatchesPage(t *testing.T) {
	value := testpdf.Form(testpdf.Field{
		Entries:    "/FT /Tx /T (name) /V (JOHNVALUE)",
		Appearance: "0.9 g 0 0 200 20 re f 0 g BT /F1 18 Tf 2 3 Td (JOHNVALUE) Tj ET",
	})
	value.Pages[0].Crop = [4]float64{60, 660, 300, 760}

	for name, tc := range map[string]struct {
		data []byte
		w, h int // at 72 dpi a point is a pixel
	}{
		"letter-rotated": {testpdf.Build(testpdf.Page{W: 612, H: 792, Rotate: 90, Content: "BT /F1 48 Tf 72 680 Td (TOP LEFT) Tj ET 1 0 0 rg 400 60 150 100 re f"}), 792, 612},
		"field":          {value.Build(), 240, 100},
	} {
		t.Run(name, func(t *testing.T) {
			clean, err := page.Normalize(t.Context(), testpdf.Engine(t), tc.data)
			if err != nil {
				t.Fatal(err)
			}
			got, w, h, err := preview.JPEG(t.Context(), testpdf.Engine(t), clean, 0, 72)
			if err != nil {
				t.Fatal(err)
			}
			if w != tc.w || h != tc.h {
				t.Errorf("size = %d x %d, want %d x %d", w, h, tc.w, tc.h)
			}
			path := filepath.Join("testdata", name+".jpg")
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			assertSamePicture(t, got, want)
		})
	}
}

func assertSamePicture(t *testing.T, got, want []byte) {
	t.Helper()
	a, b := decode(t, got), decode(t, want)
	if a.Bounds() != b.Bounds() {
		t.Fatalf("picture = %v, want %v", a.Bounds(), b.Bounds())
	}
	different := 0
	size := a.Bounds().Size()
	for y := range size.Y {
		for x := range size.X {
			if brightness(a, x, y)-brightness(b, x, y) > maxDifference || brightness(b, x, y)-brightness(a, x, y) > maxDifference {
				different++
			}
		}
	}
	if limit := maxShare * float64(size.X*size.Y); float64(different) > limit {
		t.Errorf("%d pixels differ, want at most %.0f", different, limit)
	}
}

func decode(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func brightness(img image.Image, x, y int) int {
	r, g, b, _ := img.At(x, y).RGBA()
	return int(r+g+b) / 3 >> 8
}

func TestPreview_Size(t *testing.T) {
	data := testpdf.Build(testpdf.Page{W: 612, H: 792}, testpdf.Page{W: 1191, H: 842})
	for number, want := range [][2]int{{850, 1100}, {1655, 1170}} {
		_, w, h, err := preview.JPEG(t.Context(), testpdf.Engine(t), data, number, 100)
		if err != nil || w != want[0] || h != want[1] {
			t.Errorf("page %d: %d x %d, %v, want %v", number, w, h, err, want)
		}
	}
	if _, _, _, err := preview.JPEG(t.Context(), testpdf.Engine(t), data, 2, 100); !errors.Is(err, engine.ErrDamaged) {
		t.Errorf("a page that does not exist: error = %v, want ErrDamaged", err)
	}
}
