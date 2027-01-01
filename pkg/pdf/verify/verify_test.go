package verify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// Anybody gets a time stamp for any file. It shows when the file was there, not that somebody signed it.
func TestVerify_OnlyTimestamp(t *testing.T) {
	a := newAuthority(t)
	stamped := stamp(t, contract(), a.issue("Clock", testutil.ForTimestamps))
	for want, file := range map[Status][]byte{
		StatusUnsigned: stamped,
		StatusModified: testpdf.Attacks(t, stamped)["page_replaced_after_approval"],
	} {
		report := mustCheck(t, file, a.options(t))
		if report.Status != want || len(report.Signatures) != 1 || report.Signatures[0].Level != "timestamp" {
			t.Errorf("%+v, want %s and the time stamp", report, want)
		}
	}
	// It makes a good answer worse: this one is from a service that nobody knows.
	unknown := newAuthority(t).issue("Clock", testutil.ForTimestamps)
	file := stamp(t, approve(t, contract(), a.issue("Alice", nil), nil), unknown)
	if report := mustCheck(t, file, a.options(t)); report.Status != StatusUntrusted {
		t.Errorf("%+v, want untrusted", report)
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

// A page of which nothing is visible changes nothing about the signature. Only a file that is taken in may not have one.
func TestVerify_InvisiblePage(t *testing.T) {
	a := newAuthority(t)
	file := testpdf.Build(
		testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "Contract")},
		testpdf.Page{W: 612, H: 792, Crop: [4]float64{612, 0, 700, 792}},
	)
	for want, file := range map[Status][]byte{
		StatusUnsigned: file,
		StatusValid:    seal(t, file, a.issue("Alice", nil)),
	} {
		if report := mustCheck(t, file, a.options(t)); report.Status != want || report.Pages != 2 {
			t.Errorf("%+v, want %s and 2 pages", report, want)
		}
	}
}

// The library would take gigabytes for these files, and none of them needs a sign-in.
func TestVerify_Bombs(t *testing.T) {
	o := Options{Engine: testpdf.Engine(t), Now: time.Now()}
	for name, file := range testpdf.Bombs() {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		report, err := Document(t.Context(), file, o)
		runtime.ReadMemStats(&after)
		if report != nil || !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: %+v, %v, want %v", name, report, err, ErrTooLarge)
		}
		if used := (after.TotalAlloc - before.TotalAlloc) >> 20; used > 600 {
			t.Errorf("%s: a file of %d bytes took %d MB", name, len(file), used)
		}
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
