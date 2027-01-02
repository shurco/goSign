package page_test

import (
	"crypto/elliptic"
	"errors"
	"slices"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/sign"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// Run one of them: go test -run '^$' -fuzz '^FuzzInspect$' -fuzztime 60s -fuzzminimizetime 10x ./pkg/pdf/page

// addSeeds gives the files of testpdf and the attacks on signed ones.
func addSeeds(f *testing.F) {
	cert := testutil.NewCert("Acme", testutil.ECKey(elliptic.P256()), nil, nil)
	sealed := func(file []byte) []byte {
		signed, err := sign.Seal(f.Context(), file, sign.Options{Signer: cert.Key, Cert: cert.Certificate, Name: "Seal"})
		if err != nil {
			f.Fatalf("seal: %v", err)
		}
		return signed
	}
	for _, file := range testpdf.Seeds() {
		f.Add(file)
	}
	for _, attacks := range []map[string][]byte{
		testpdf.Attacks(f, sealed(testpdf.Seeds()[0])), testpdf.PackedAttacks(f, sealed(testpdf.Packed())),
	} {
		for _, file := range attacks {
			f.Add(file)
		}
	}
}

// refused fails if the error is none that a file may get.
func refused(t *testing.T, err error, more ...error) {
	t.Helper()

	known := append(more, engine.ErrDamaged, engine.ErrTooLarge, engine.ErrTooManyPages, engine.ErrTimeout)
	if !slices.ContainsFunc(known, func(want error) bool { return errors.Is(err, want) }) {
		t.Fatalf("unknown error: %v", err)
	}
}

func FuzzInspect(f *testing.F) {
	addSeeds(f)
	e := testpdf.FuzzEngine(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		info, err := page.Inspect(t.Context(), e, data)
		if err != nil {
			refused(t, err)
			return
		}
		if info.Encrypted {
			return
		}
		if n := len(info.Pages); n == 0 || n > testpdf.FuzzLimits.MaxPages {
			t.Fatalf("%d pages", n)
		}
		for _, size := range info.Pages {
			if !(max(size.W, size.H) <= testpdf.FuzzLimits.MaxSidePt) {
				t.Fatalf("a page of %g x %g points", size.W, size.H)
			}
		}
	})
}

func FuzzNormalize(f *testing.F) {
	addSeeds(f)
	e := testpdf.FuzzEngine(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		clean, err := page.Normalize(t.Context(), e, data)
		if err != nil {
			refused(t, err, engine.ErrEncrypted, engine.ErrActiveContent)
			return
		}
		if size := int64(len(clean)); size > testpdf.FuzzLimits.MaxBytes {
			t.Fatalf("a file of %d bytes", size)
		}
		info, err := page.Inspect(t.Context(), e, clean)
		if errors.Is(err, engine.ErrTimeout) {
			return
		}
		if err != nil || info.Encrypted || info.Signed || info.HasForm {
			t.Fatalf("the new file: %+v, %v, want one that opens, without a form and a signature", info, err)
		}
		if original, err := page.Inspect(t.Context(), e, data); err == nil && !slices.Equal(info.Pages, original.Pages) {
			t.Fatalf("the pages of the new file: %v, want %v", info.Pages, original.Pages)
		}
	})
}
