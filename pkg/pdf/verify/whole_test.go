package verify

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/digitorus/pdfsign"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// The signature is right and nobody changed the file. But one program shows another contract than the next.
func TestVerify_Ambiguous(t *testing.T) {
	a := newAuthority(t)
	signer, clock := a.issue("Alice", nil), a.issue("Clock", testutil.ForTimestamps)
	const cases = 34
	if found := len(testpdf.Ambiguous(1)); found != cases {
		t.Errorf("%d files, want %d", found, cases)
	}
	for name, file := range testpdf.Ambiguous(1) {
		// The first pass tells how long the signed file is.
		length := len(approve(t, file, signer, nil))
		signed := approve(t, testpdf.Ambiguous(length)[name], signer, nil)
		if len(signed) != length {
			t.Fatalf("%s: %d bytes, want %d", name, len(signed), length)
		}
		report := mustCheck(t, signed, a.options(t))
		if report.Status != StatusModified || len(report.Signatures) != 1 || report.Signatures[0].Integrity != CheckPassed {
			t.Errorf("%s: %+v, want modified", name, report)
		}
		if report := mustCheck(t, stamp(t, signed, clock), a.options(t)); report.Status != StatusModified {
			t.Errorf("%s with a time stamp: %+v, want modified", name, report)
		}
	}
}

// Files as other programs write them stay valid, also with more signatures.
func TestVerify_Sound(t *testing.T) {
	a := newAuthority(t)
	alice, bob, clock := a.issue("Alice", nil), a.issue("Bob", nil), a.issue("Clock", testutil.ForTimestamps)
	visible := func(b *pdfsign.SignBuilder) { b.Page(1).Appearance(pdfsign.NewAppearance(200, 50).Standard(), 72, 72) }
	for name, file := range testpdf.Sound() {
		once := approve(t, file, alice, visible)
		for kind, signed := range map[string][]byte{
			"one signature": once, "two signatures": approve(t, once, bob, visible), "seal and time stamp": stamp(t, seal(t, file, alice), clock),
		} {
			if report := mustCheck(t, signed, a.options(t)); report.Status != StatusValid {
				t.Errorf("%s, %s: %+v, want valid", name, kind, report)
			}
		}
	}
}

// What the import of a template accepts has to pass the check of the finished file too.
func TestSound_Large(t *testing.T) {
	file := testpdf.File{
		Catalog: "/Outlines 4 0 R", Pages: []testpdf.Page{{W: 612, H: 792}},
		Objects: slices.Concat([]string{"[" + strings.Repeat("0 ", 250_000) + "]"}, slices.Repeat([]string{"null"}, 210_000)),
	}.Build()
	if err := Sound(t.Context(), file); err != nil {
		t.Errorf("many values and objects: %v, want nil", err)
	}
}

// A signature writes a new end. These are ends that somebody signs with a program of his own.
func TestSound_LastMark(t *testing.T) {
	file := testpdf.Sound()["updates"]
	for name, end := range map[string]string{
		"a comment like the last mark": "%startxref 9\n", "a mark too far away": strings.Repeat(" ", markWindow),
	} {
		if err := Sound(t.Context(), append(bytes.Clone(file), end...)); !errors.Is(err, ErrAmbiguous) {
			t.Errorf("%s: %v, want %v", name, err, ErrAmbiguous)
		}
	}
}

// What a file may take is for all its revisions together.
func TestVerify_OneBudget(t *testing.T) {
	a := newAuthority(t)
	alice, bob := a.issue("Alice", nil), a.issue("Bob", nil)
	file := testpdf.File{
		Catalog: "/Outlines 4 0 R", Pages: []testpdf.Page{{W: 612, H: 792}},
		Objects: []string{"<< /X [" + strings.Repeat("[]", maxParsed*2/3/weightOfArray) + "] >>"},
	}.Build()
	once := approve(t, file, alice, nil)
	if report := mustCheck(t, once, a.options(t)); report.Status != StatusValid {
		t.Fatalf("one signature: %+v, want valid", report)
	}
	if _, err := Document(t.Context(), approve(t, once, bob, nil), a.options(t)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("two signatures: %v, want %v", err, ErrTooLarge)
	}
}
