package engine_test

import (
	"errors"
	"math/rand/v2"
	"runtime"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// A drawing of 200 x 200 inches is a normal file: the picture gets smaller instead of an error.
func TestDoc_JPEG_LowersDPI(t *testing.T) {
	err := testEngine(t).Do(t.Context(), testpdf.Build(testpdf.Page{W: 14_400, H: 14_400}), func(d *engine.Doc) error {
		_, w, h, err := d.JPEG(0, 150)
		if w*h > engine.Defaults.MaxPixels || w < 6000 || w != h {
			t.Errorf("picture = %d x %d, want a square just under %d pixels", w, h, engine.Defaults.MaxPixels)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The picture takes 150 MB in the memory of PDFium. In the Go heap it would wait there for the garbage collector,
// together with the smaller copies that the memory grew from: that killed a process with 1 GB.
func TestDoc_JPEG_OutsideOfTheHeap(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the memory of PDFium is in the heap here")
	}
	e := testEngine(t)
	data := testpdf.Build(testpdf.Page{W: 14_400, H: 14_400})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := e.Do(t.Context(), data, func(d *engine.Doc) error {
		_, _, _, err := d.JPEG(0, 150)
		return err
	})
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if got := (after.TotalAlloc - before.TotalAlloc) >> 20; got > 50 {
		t.Errorf("%d MB went through the Go heap, want less than 50", got)
	}
}

func TestDoc_Save(t *testing.T) {
	e := testEngine(t)
	var saved []byte
	err := e.Do(t.Context(), testpdf.Build(letter(testpdf.Line(72, 700, "ONE")), letter("")), func(d *engine.Doc) (err error) {
		saved, err = d.Save()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	err = e.Do(t.Context(), saved, func(d *engine.Doc) error {
		if d.Pages() != 2 {
			t.Errorf("pages = %d, want 2", d.Pages())
		}
		return nil
	})
	if err != nil {
		t.Errorf("open the saved file: %v", err)
	}
}

// The files of one Do share the limit: many small ones are as large as one that is too large.
func TestDoc_Save_Limit(t *testing.T) {
	c := engine.Defaults
	c.MaxBytes = 5 << 20 // with the limit of the server the three files take many seconds
	e, err := engine.New(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	noise := make([]byte, 2<<20) // PDFium compresses the content, so it has to be random
	_, _ = rand.NewChaCha8([32]byte{}).Read(noise)
	err = e.Do(t.Context(), testpdf.Build(letter(string(noise))), func(d *engine.Doc) error {
		for i := range 2 {
			if _, err := d.Save(); err != nil {
				t.Fatalf("file %d: %v", i, err)
			}
		}
		_, err := d.Save()
		return err
	})
	if !errors.Is(err, engine.ErrTooLarge) {
		t.Errorf("error = %v, want ErrTooLarge", err)
	}
}
