package form_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/form"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// Run it: go test -run '^$' -fuzz '^FuzzFields$' -fuzztime 60s -fuzzminimizetime 10x ./pkg/pdf/form

func FuzzFields(f *testing.F) {
	for _, file := range testpdf.Seeds() {
		f.Add(file)
	}
	e := testpdf.FuzzEngine(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		fields, _, err := form.Fields(t.Context(), e, data)
		if err != nil {
			known := []error{engine.ErrDamaged, engine.ErrEncrypted, engine.ErrTooLarge, engine.ErrTooManyPages, engine.ErrTimeout, engine.ErrTooManyFields}
			if !slices.ContainsFunc(known, func(want error) bool { return errors.Is(err, want) }) {
				t.Fatalf("unknown error: %v", err)
			}
			return
		}
		for _, field := range fields {
			if len(field.Places) == 0 {
				t.Fatalf("a field without a place: %+v", field)
			}
			for _, place := range field.Places {
				r := place.Rect
				if !(r.X >= 0 && r.Y >= 0 && r.W > 0 && r.H > 0 && r.X+r.W <= 1.000001 && r.Y+r.H <= 1.000001) {
					t.Fatalf("a place outside its page: %+v", r)
				}
				if place.Option < -1 || place.Option >= len(field.Options) {
					t.Fatalf("a place for option %d of %d", place.Option, len(field.Options))
				}
			}
		}
	})
}
