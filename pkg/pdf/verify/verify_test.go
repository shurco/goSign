package verify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/digitorus/pdfsign"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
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
	if len(names) != 7 {
		t.Errorf("attacks = %v, want 7", names)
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
	forged := testpdf.Update(t, first, map[uint32]string{page.Key("Contents").GetPtr().GetID(): testpdf.Stream("", "")}, "")

	for name, file := range map[string][]byte{
		"signature after a certification": approve(t, seal(t, contract(), alice), bob, nil),
		"content, then a signature":       approve(t, forged, bob, nil),
		"content, then a time stamp":      stamp(t, forged, clock),
		"scale of a page":                 with(t, first, page, "/UserUnit 2"),
		"script":                          with(t, first, root, "/OpenAction << /S /JavaScript /JS (1) >>"),
		"two values for one key":          with(t, first, root, "/DSS << >> /DSS << /Certs [] >>"),
		"field with an old signature":     withVisibleField(t, first, root.Key("AcroForm").Key("Fields").Index(0).Key("V").GetPtr().GetID()),
		"visible time stamp":              stamp(t, withVisibleField(t, first, 0), clock),
		"object that no table lists":      with(t, append(slices.Clone(first), "4 0 obj\nnull\nendobj\n"...), root, "/DSS << >>"),
	} {
		if report := mustCheck(t, file, a.options(t)); report.Status != StatusModified {
			t.Errorf("%s: %+v, want modified", name, report)
		}
	}
}

func TestVerify_Unsigned(t *testing.T) {
	a := newAuthority(t)
	file := contract()
	sum := sha256.Sum256(file)
	emptyField := testpdf.Form(testpdf.Field{Entries: "/FT /Sig /T (Signature)"}).Build()
	for name, report := range map[string]*Report{
		"plain":       mustCheck(t, file, a.options(t)),
		"updated":     mustCheck(t, testpdf.Update(t, file, map[uint32]string{3: "<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>"}, ""), a.options(t)),
		"empty field": mustCheck(t, emptyField, a.options(t)),
	} {
		if report.Status != StatusUnsigned || report.Signatures == nil || len(report.Signatures) != 0 {
			t.Errorf("%s: %+v, want unsigned", name, report)
		}
		if name == "plain" && (report.Pages != 2 || report.SHA256 != hex.EncodeToString(sum[:])) {
			t.Errorf("%+v, want 2 pages and the hash of the file", report)
		}
	}
}

func TestVerify_StrippedSignature(t *testing.T) {
	a := newAuthority(t)
	first := approve(t, contract(), a.issue("Alice", nil), nil)
	second := approve(t, first, a.issue("Bob", nil), nil)
	onlyFirst := testpdf.Dictionary(rootOf(t, first))
	report := mustCheck(t, testpdf.Update(t, second, map[uint32]string{rootOf(t, second).GetPtr().GetID(): onlyFirst}, ""), a.options(t))
	if report.Status != StatusModified || len(report.Signatures) != 2 {
		t.Fatalf("%+v, want modified and both signatures", report)
	}
	var signers []string
	for _, signature := range report.Signatures {
		signers = append(signers, signature.Signer)
	}
	if !slices.Equal(signers, []string{"Alice", "Bob"}) {
		t.Errorf("signers = %v, want also the one of the removed signature", signers)
	}
}

// One wrong byte at the end of the file must not make it look unsigned.
func TestVerify_BrokenSignature(t *testing.T) {
	a := newAuthority(t)
	sealed := seal(t, contract(), a.issue("Alice", nil))
	last := bytes.LastIndex(sealed, []byte("startxref"))
	sealed[last] = 'S'
	if report := mustCheck(t, sealed, a.options(t)); report.Status != StatusModified {
		t.Errorf("%+v, want modified", report)
	}
}

func TestVerify_PageCountDiffers(t *testing.T) {
	a := newAuthority(t)
	file := []byte(strings.Replace(string(contract()), "/Count 2", "/Count 1", 1))
	report := mustCheck(t, seal(t, file, a.issue("Alice", nil)), a.options(t))
	if report.Status != StatusModified {
		t.Errorf("%+v, want modified", report)
	}
}

func TestVerify_Limits(t *testing.T) {
	o := Options{Engine: testpdf.Engine(t), Now: time.Now()}
	tooManyPages := testpdf.Build(slices.Repeat([]testpdf.Page{{W: 612, H: 792}}, 601)...)
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"empty":          {nil, ErrNotPDF},
		"text":           {[]byte("not a PDF"), ErrNotPDF},
		"only a header":  {[]byte("%PDF-1.7\n"), ErrNotPDF},
		"51 MB":          {append([]byte("%PDF-1.7\n"), make([]byte, 51<<20)...), ErrTooLarge},
		"too many pages": {tooManyPages, ErrTooLarge},
	} {
		if report, err := Document(t.Context(), c.data, o); report != nil || !errors.Is(err, c.want) {
			t.Errorf("%s: %+v, %v, want %v", name, report, err, c.want)
		}
	}

	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if report, err := Document(ended, contract(), o); report != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %+v, %v", report, err)
	}
	if report, err := Document(t.Context(), contract(), Options{HTTP: http.DefaultClient}); report != nil || err == nil {
		t.Errorf("no engine: %+v, %v, want an error", report, err)
	}
}
