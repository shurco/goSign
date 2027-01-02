package testpdf

import (
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
)

func TestBuild_Opens(t *testing.T) {
	data := Build(
		Page{W: 612, H: 792, Content: Line(72, 700, "FIRST")},
		Page{W: 200, H: 300, Crop: [4]float64{10, 20, 110, 220}, Rotate: 90},
	)
	err := Engine(t).Do(t.Context(), data, func(d *engine.Doc) error {
		if d.Pages() != 2 {
			t.Fatalf("pages = %d, want 2", d.Pages())
		}
		for page, want := range []engine.Size{{W: 612, H: 792}, {W: 200, H: 100}} {
			if got, err := d.Size(page); err != nil || got != want {
				t.Errorf("page %d: size = %v, %v, want %v", page, got, err, want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
