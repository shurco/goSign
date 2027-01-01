package page_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// Run it: go test -run '^$' -fuzz '^FuzzErase$' -fuzztime 60s -fuzzminimizetime 10x ./pkg/pdf/page

// FuzzErase reads the tags of any file and takes them out of it.
func FuzzErase(f *testing.F) {
	for _, file := range testpdf.Seeds() {
		f.Add(file)
	}
	f.Add(testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "{{signature}}") + testpdf.Line(72, 660, "a {{date}}")}))
	e := testpdf.FuzzEngine(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, err := page.NormalizeErasing(t.Context(), e, data, allTags)
		known := []error{engine.ErrDamaged, engine.ErrEncrypted, engine.ErrTooLarge, engine.ErrTooManyPages, engine.ErrTimeout, engine.ErrActiveContent}
		if err != nil && !slices.ContainsFunc(known, func(want error) bool { return errors.Is(err, want) }) {
			t.Fatalf("unknown error: %v", err)
		}
	})
}
