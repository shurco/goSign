package verify

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/digitorus/pdfsign"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

func TestVerify_Attacks(t *testing.T) {
	a := newAuthority(t)
	signer := a.issue("Alice", nil)
	files := map[string][]byte{"approval": approve(t, contract(), signer, nil), "certification": seal(t, contract(), signer)}
	names := map[string]bool{}
	for kind, signed := range files {
		if report := mustCheck(t, signed, a.options(t)); report.Status != StatusValid {
			t.Fatalf("%s: the file without an attack is %+v", kind, report)
		}
		for name, attacked := range testpdf.Attacks(t, signed) {
			names[name] = true
			report := mustCheck(t, attacked, a.options(t))
			if report.Status != StatusModified || len(report.Signatures) != 1 || report.Signatures[0].Conclusion != "TOTAL-FAILED" {
				t.Errorf("%s, %s: %+v, want modified", kind, name, report)
			}
		}
	}
	if len(names) != 10 {
		t.Errorf("attacks = %v, want 10", names)
	}
}

func TestVerify_PackedAttacks(t *testing.T) {
	a := newAuthority(t)
	signer := a.issue("Alice", nil)
	for kind, signed := range map[string][]byte{"approval": approve(t, testpdf.Packed(), signer, nil), "certification": seal(t, testpdf.Packed(), signer)} {
		if report := mustCheck(t, signed, a.options(t)); report.Status != StatusValid {
			t.Fatalf("%s: the file without an attack is %+v", kind, report)
		}
		attacks := testpdf.PackedAttacks(t, signed)
		if len(attacks) != 2 {
			t.Errorf("%s: %d attacks, want 2", kind, len(attacks))
		}
		for name, attacked := range attacks {
			if report := mustCheck(t, attacked, a.options(t)); report.Status != StatusModified {
				t.Errorf("%s, %s: %+v, want modified", kind, name, report)
			}
		}
	}
}

// The pictures of PDFium alone find a page that has changed, also when the comparison of the objects
// sees nothing.
func TestVerify_Pictures(t *testing.T) {
	a := newAuthority(t)
	alice, bob := a.issue("Alice", nil), a.issue("Bob", nil)
	plain, packed := approve(t, contract(), alice, nil), approve(t, testpdf.Packed(), alice, nil)
	attacks, packedAttacks := testpdf.Attacks(t, plain), testpdf.PackedAttacks(t, packed)
	looks := func(file, signed []byte, fields []drawnField) error {
		return newSource(t.Context(), file).looksSame(testpdf.Engine(t), len(signed), nil, fields)
	}
	for name, err := range map[string]error{
		"page_replaced_after_approval": looks(attacks["page_replaced_after_approval"], plain, nil),
		"reference_wraps":              looks(attacks["reference_wraps"], plain, nil),
		"predictor":                    looks(packedAttacks["predictor"], packed, nil),
		"object_stream_rewritten":      looks(packedAttacks["object_stream_rewritten"], packed, nil),
		"field that is not hidden":     looks(signWith(t, plain, person(bob), field{}), plain, nil),
	} {
		if !errors.Is(err, errDoubt) {
			t.Errorf("%s: %v, want a doubt", name, err)
		}
	}
	if err := looks(signWith(t, plain, person(bob), field{}), plain, []drawnField{{page: 0, index: 0}}); err != nil {
		t.Errorf("only a hidden field: %v", err)
	}
}

func TestVerify_AllowedUpdates(t *testing.T) {
	a := newAuthority(t)
	alice, bob := a.issue("Alice", nil), a.issue("Bob", nil)
	clock := a.issue("Clock", testutil.ForTimestamps)
	first := approve(t, contract(), alice, nil)
	stream := testpdf.File{Pages: []testpdf.Page{{W: 612, H: 792}, {W: 612, H: 792}}, XrefStream: true}.Build()
	visible := func(b *pdfsign.SignBuilder) { b.Page(1).Appearance(pdfsign.NewAppearance(200, 50).Standard(), 72, 72) }
	second := approve(t, first, bob, visible)

	for name, c := range map[string]struct {
		file   []byte
		levels []string
	}{
		"second signature":            {second, []string{"B-B", "B-B"}},
		"time stamp":                  {stamp(t, first, clock), []string{"B-B", "timestamp"}},
		"both":                        {stamp(t, second, clock), []string{"B-B", "B-B", "timestamp"}},
		"time stamp of a sealed file": {stamp(t, seal(t, contract(), alice), clock), []string{"B-B", "timestamp"}},
		"tables that are streams":     {approve(t, approve(t, stream, alice, nil), bob, visible), []string{"B-B", "B-B"}},
		"data for a later check":      {with(t, second, rootOf(t, second), "/DSS << /Certs [] >>"), []string{"B-B", "B-B"}},
	} {
		report := mustCheck(t, c.file, a.options(t))
		if report.Status != StatusValid || report.Pages != 2 {
			t.Errorf("%s: %+v, want valid", name, report)
		}
		var levels []string
		for _, signature := range report.Signatures {
			levels = append(levels, signature.Level)
		}
		if slices.Sort(levels); !slices.Equal(levels, c.levels) {
			t.Errorf("%s: levels = %v, want %v", name, levels, c.levels)
		}
	}
}

// What an update of a signed file must not do, although it comes with a good signature or time stamp.
func TestVerify_RefusedUpdates(t *testing.T) {
	a := newAuthority(t)
	alice, bob := a.issue("Alice", nil), a.issue("Bob", nil)
	clock := a.issue("Clock", testutil.ForTimestamps)
	first := approve(t, contract(), alice, nil)
	root, page := rootOf(t, first), pageOf(t, first)
	// The second reference leads to nothing when it is signed. It has another generation, which some
	// programs do not look at.
	unfinished := approve(t, testpdf.File{
		Pages:   []testpdf.Page{{W: 612, H: 792, Extra: "/Contents [4 0 R 90 1 R]"}},
		Objects: []string{testpdf.Stream("", testpdf.Line(72, 700, "Contract"))},
	}.Build(), alice, nil)
	old := root.Key("AcroForm").Key("Fields").Index(0)
	borrowed := testpdf.Update(t, first, map[uint32]string{
		90: fmt.Sprintf("<< /Type /Annot /Subtype /Widget /FT /Sig /T (Cover) /F 4 /Rect [0 0 612 792] /V %d 0 R >>", old.Key("V").GetPtr().GetID()),
		root.GetPtr().GetID(): strings.TrimSuffix(testpdf.Dictionary(root, "AcroForm"), ">>") +
			fmt.Sprintf("/AcroForm << /SigFlags 3 /Fields [%d 0 R 90 0 R] >> >>", old.GetPtr().GetID()),
		page.GetPtr().GetID(): strings.TrimSuffix(testpdf.Dictionary(page), ">>") + "/Annots [90 0 R] >>",
	}, "")
	forged := testpdf.Update(t, first, map[uint32]string{page.Key("Contents").GetPtr().GetID(): testpdf.Stream("", "")}, "")

	for name, file := range map[string][]byte{
		"signature after a certification": approve(t, seal(t, contract(), alice), bob, nil),
		"content, then a signature":       approve(t, forged, bob, nil),
		"content, then a time stamp":      stamp(t, forged, clock),
		"scale of a page":                 with(t, first, page, "/UserUnit 2"),
		"script":                          with(t, first, root, "/OpenAction << /S /JavaScript /JS (1) >>"),
		"two values for one key":          with(t, first, root, "/DSS << >> /DSS << /Certs [] >>"),
		"field with an old signature":     borrowed,
		"visible time stamp":              signWith(t, first, timeService(clock), field{}),
		"time stamp of unclear size":      signWith(t, first, timeService(clock), field{rect: "[ZERO 1 R ZERO 1 R WIDTH 1 R HEIGHT 1 R]"}),
		"time stamp with a wrapped size":  signWith(t, first, timeService(clock), field{rect: "[0 0 18446744073709551616 0]"}),
		"one field on two pages":          signWith(t, first, person(bob), field{pages: 2}),
		"new object for an old reference": testpdf.Update(t, unfinished, map[uint32]string{90: testpdf.Stream("", testpdf.Line(72, 700, "Forged"))}, ""),
		"reference to nothing":            with(t, first, root, "/DSS << /Certs [90 0 R] >>"),
		"object that no table lists":      with(t, append(slices.Clone(first), "4 0 obj\nnull\nendobj\n"...), root, "/DSS << >>"),
	} {
		if report := mustCheck(t, file, a.options(t)); report.Status != StatusModified {
			t.Errorf("%s: %+v, want modified", name, report)
		}
	}
}

// Two persons may sign one after the other. The second one can cover what the first has signed, so the
// report tells where he drew.
func TestVerify_LaterSignatureDraws(t *testing.T) {
	a := newAuthority(t)
	bob := a.issue("Bob", nil)
	first := approve(t, contract(), a.issue("Alice", nil), nil)
	for name, c := range map[string]struct {
		file []byte
		page int
	}{
		"over the whole page": {signWith(t, first, person(bob), field{}), 1},
		"on the second page":  {approve(t, first, bob, func(b *pdfsign.SignBuilder) { b.Page(2).Appearance(pdfsign.NewAppearance(200, 50).Standard(), 72, 72) }), 2},
		"nowhere":             {approve(t, first, bob, nil), 0},
	} {
		report := mustCheck(t, c.file, a.options(t))
		if report.Status != StatusValid || len(report.Signatures) != 2 || report.Signatures[0].AddedToPage != 0 || report.Signatures[1].AddedToPage != c.page {
			t.Errorf("%s: %+v, want valid and page %d", name, report, c.page)
		}
	}
}
