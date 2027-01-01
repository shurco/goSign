package verify

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/digitorus/pkcs7"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// The signed attributes can have a hash that nothing here has. The hash inside of adbe.pkcs7.sha1 and of a
// time stamp is known all the same, and shows a change.
func TestVerify_KnownHashInside(t *testing.T) {
	a := newAuthority(t)
	first := approve(t, contract(), a.issue("Alice", nil), nil)
	bob, clock := a.issue("Bob", nil), a.issue("Clock", testutil.ForTimestamps)

	for name, test := range map[string]struct {
		by           signer
		rect, signer string
	}{
		"adbe.pkcs7.sha1":                    {sha1Detached(bob, false), "", "Bob"},
		"adbe.pkcs7.sha1 without attributes": {sha1Detached(bob, true), "", "Bob"},
		"time stamp":                         {timeService(clock), "[0 0 0 0]", "Clock"},
	} {
		t.Run(name, func(t *testing.T) {
			signed := signWith(t, first, swapped(test.by, pkcs7.OIDDigestAlgorithmSHA256, unknownDigest), field{rect: test.rect})
			if got := byName(t, mustCheck(t, signed, a.options(t)), test.signer); got.Integrity != CheckUnknown {
				t.Fatalf("untouched: %+v, want integrity unknown", got)
			}
			changed := bytes.Replace(signed, []byte("Contract"), []byte("Contrast"), 1)
			if got := byName(t, mustCheck(t, changed, a.options(t)), test.signer); got.Integrity != CheckFailed {
				t.Errorf("after a change: %+v, want integrity failed", got)
			}
		})
	}
}

// A supported algorithm that does not verify is a change.
func TestVerify_WrongSignature(t *testing.T) {
	a := newAuthority(t)
	other := signer{"ETSI.CAdES.detached", func(t *testing.T, signed []byte) []byte {
		return person(a.issue("Bob", nil)).sign(t, append(signed, '!'))
	}}
	report := mustCheck(t, signWith(t, approve(t, contract(), a.issue("Alice", nil), nil), other, field{}), a.options(t))
	if got := byName(t, report, "Bob"); report.Status != StatusModified || got.Integrity != CheckFailed || got.SerialNumber == "" {
		t.Errorf("report: %+v, want modified and the claimed signer", report)
	}
}

// withoutRange is a file whose only signature does not say which bytes it covers.
func withoutRange(contents []byte, entries string) []byte {
	return testpdf.Form(testpdf.Field{
		Entries: fmt.Sprintf("/FT /Sig /T (Signature) /V << /Type /Sig /Contents <%x> %s >>", contents, entries),
	}).Build()
}

func TestVerify_WithoutByteRange(t *testing.T) {
	a := newAuthority(t)
	cert := ivan()
	message := swap(t, person(cert).sign(t, []byte("something")), ecdsaWithSHA256, gostSignature)
	report := mustCheck(t, withoutRange(message, "/M (D:20260102150405+01'00')"), a.options(t))
	if report.Status != StatusUnverified || len(report.Signatures) != 1 {
		t.Fatalf("report: %+v, want unverified", report)
	}
	got := report.Signatures[0]
	want := Signature{
		Integrity: CheckUnknown, Trust: CheckUnknown, Revocation: CheckUnknown, Coverage: CheckUnknown, Conclusion: indeterminate,
		Name: "Иванов Иван Иванович", NameInCertificate: true, Signer: "Иванов Иван", Issuer: "Иванов Иван", Organization: "ООО «Ромашка»", Country: "BY",
		SerialNumber: strings.ToUpper(cert.SerialNumber.Text(16)), Fingerprint: fmt.Sprintf("%x", sha256.Sum256(cert.Raw)),
		SignedAt: got.SignedAt,
	}
	if got != want {
		t.Errorf("signature: %+v, want %+v", got, want)
	}
	if at := time.Date(2026, 1, 2, 14, 4, 5, 0, time.UTC); got.SignedAt == nil || !got.SignedAt.Equal(at) {
		t.Errorf("signed at %v, want %v", got.SignedAt, at)
	}

	// The /Name of the dictionary goes before the subject, without characters that change the direction
	// of the text, and not longer than a name.
	long := strings.Repeat("я", 5000)
	report = mustCheck(t, withoutRange(message, "/Name "+text("Jan\u202e "+long)), a.options(t))
	if name := report.Signatures[0].Name; name != "Jan "+long[:2*(maxText-4)] {
		t.Errorf("name: %d bytes, %.20q", len(name), name)
	}

	// A prepared place for a signature has nobody who signed.
	report = mustCheck(t, withoutRange(make([]byte, 1000), ""), a.options(t))
	if report.Status != StatusModified || report.Signatures[0].Integrity != CheckFailed || report.Signatures[0].Signer != "" {
		t.Errorf("placeholder: %+v, want modified without a signer", report)
	}
}

// An update cannot take the range away to hide what was signed.
func TestVerify_RangeTakenAway(t *testing.T) {
	a := newAuthority(t)
	signed := approve(t, contract(), a.issue("Alice", nil), nil)
	signature := rootOf(t, signed).Key("AcroForm").Key("Fields").Index(0).Key("V")
	bare := testpdf.Update(t, signed, map[uint32]string{signature.GetPtr().GetID(): testpdf.Dictionary(signature, "ByteRange")}, "")
	if report := mustCheck(t, bare, a.options(t)); report.Status != StatusModified {
		t.Errorf("report: %+v, want modified", report)
	}
}

// Without /ByteRange nothing tells what was signed. That is no doubt only for a signature that could not be
// checked with it either.
func TestVerify_RangeRenamed(t *testing.T) {
	a := newAuthority(t)
	signed := approve(t, contract(), a.issue("Alice", nil), nil)
	changed := bytes.Replace(bytes.Replace(signed, []byte("/ByteRange"), []byte("/ByteRangX"), 1), []byte("Contract"), []byte("Contrast"), 1)
	report := mustCheck(t, changed, a.options(t))
	if got := byName(t, report, "Alice"); report.Status != StatusModified || got.Integrity != CheckFailed {
		t.Errorf("report: %+v, want modified", report)
	}

	cert := ivan()
	message := person(cert).sign(t, []byte("something"))
	for name, test := range map[string]struct {
		contents []byte
		entries  string
		want     Status
	}{
		"all that can be checked": {message, "/SubFilter /ETSI.CAdES.detached", StatusModified},
		"unknown SubFilter":       {message, "/SubFilter /ETSI.Other", StatusUnverified},
		"no SubFilter":            {message, "", StatusUnverified},
		"unknown curve":           {swap(t, message, p256, sm2Curve), "/SubFilter /ETSI.CAdES.detached", StatusUnverified},
		"unknown algorithm":       {swap(t, message, ecdsaWithSHA256, sm2WithSM3), "/SubFilter /ETSI.CAdES.detached", StatusUnverified},
		"unknown digest": {
			swap(t, message, pkcs7.OIDDigestAlgorithmSHA256, unknownDigest), "/SubFilter /ETSI.CAdES.detached", StatusUnverified,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if report := mustCheck(t, withoutRange(test.contents, test.entries), a.options(t)); report.Status != test.want {
				t.Errorf("report: %+v, want %s", report, test.want)
			}
		})
	}

	rsaBob := testutil.NewCert("Bob", testutil.RSAKey(), a.Cert, nil)
	entries := fmt.Sprintf("/SubFilter /%s /Cert <%x>", rsaFilter, rsaBob.Raw)
	report = mustCheck(t, withoutRange(rsaSHA1().sign(t, []byte("something")), entries), a.options(t))
	if report.Status != StatusModified {
		t.Errorf("%s: %+v, want modified", rsaFilter, report)
	}
}
