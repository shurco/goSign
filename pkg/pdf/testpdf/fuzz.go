package testpdf

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/shurco/firmisto/pkg/pdf/engine"
)

// FuzzLimits are the limits of the engine of a fuzz test: small, so that one bad input does not stop the run.
var FuzzLimits = func() engine.Config {
	limits := engine.Defaults
	limits.Timeout, limits.MaxPages, limits.MemoryMB = 5*time.Second, 20, 128
	return limits
}()

var startFuzz = sync.OnceValues(func() (*engine.Engine, error) {
	return engine.New(context.Background(), FuzzLimits)
})

// FuzzEngine is one engine with FuzzLimits for the whole fuzz process.
func FuzzEngine(t testing.TB) *engine.Engine {
	t.Helper()
	return started(t, startFuzz)
}

// Seeds are small files for a fuzz test to start from.
func Seeds() [][]byte {
	contract := Page{W: 612, H: 792, Content: Line(72, 700, "Contract")}
	form := Form(Field{Entries: "/FT /Tx /T (name) /V (JOHN)", Appearance: "BT /F1 12 Tf 2 5 Td (JOHN) Tj ET"})
	return [][]byte{
		Build(contract),
		Build(contract, Page{W: 200, H: 300, Crop: [4]float64{10, 20, 110, 220}, Rotate: 90}),
		File{Pages: []Page{contract}, XrefStream: true}.Build(),
		form.Build(),
		Choices().Build(),
		Packed(),
	}
}

// Shown are the pictures of all pages, as PDFium draws them.
func Shown(ctx context.Context, e *engine.Engine, data []byte) ([][]byte, error) {
	var pictures [][]byte
	err := e.Do(ctx, data, func(d *engine.Doc) error {
		for page := range d.Pages() {
			picture, _, _, err := d.JPEG(page, 72)
			if err != nil {
				return err
			}
			pictures = append(pictures, picture)
		}
		return nil
	})
	return pictures, err
}
