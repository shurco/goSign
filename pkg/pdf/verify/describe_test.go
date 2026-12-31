package verify

import (
	"bytes"
	"crypto"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/digitorus/pkcs7"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// Algorithms that nothing here can check. Each has the length of the one that it takes the place of.
var (
	ecdsaWithSHA256 = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}
	sm2WithSM3      = asn1.ObjectIdentifier{1, 2, 156, 10197, 1, 501}
	gostSignature   = asn1.ObjectIdentifier{1, 2, 643, 7, 1, 1, 3, 2}
	p256            = asn1.ObjectIdentifier{1, 2, 840, 10045, 3, 1, 7}
	sm2Curve        = asn1.ObjectIdentifier{1, 2, 156, 10197, 1, 301}
	unknownDigest   = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 127}
)

// swap puts another object identifier of the same length in the place of the last one.
func swap(t *testing.T, data []byte, from, to asn1.ObjectIdentifier) []byte {
	t.Helper()

	old, _ := asn1.Marshal(from)
	now, _ := asn1.Marshal(to)
	at := bytes.LastIndex(data, old)
	if at < 0 || len(old) != len(now) {
		t.Fatalf("%v cannot take the place of %v", to, from)
	}
	data = bytes.Clone(data)
	copy(data[at:], now)
	return data
}

func swapped(by signer, from, to asn1.ObjectIdentifier) signer {
	return signer{by.subFilter, func(t *testing.T, signed []byte) []byte { return swap(t, by.sign(t, signed), from, to) }}
}

func text(s string) string {
	hex := "<FEFF"
	for _, unit := range utf16.Encode([]rune(s)) {
		hex += fmt.Sprintf("%04X", unit)
	}
	return hex + ">"
}

// ivan is a certificate with a subject as national authorities write it.
func ivan() *testutil.Cert {
	return testutil.NewCert("Иванов Иван", testutil.ECKey(elliptic.P256()), nil, func(c *x509.Certificate) {
		c.Subject.Organization, c.Subject.Country = []string{"ООО «Ромашка»"}, []string{"BY"}
		c.Subject.ExtraNames = []pkix.AttributeTypeAndValue{
			{Type: asn1.ObjectIdentifier{2, 5, 4, 4}, Value: "Иванов"}, {Type: asn1.ObjectIdentifier{2, 5, 4, 42}, Value: "Иван Иванович"},
		}
	})
}

// sha1Detached is the signature of adbe.pkcs7.sha1: the content is the hash of the signed bytes.
func sha1Detached(cert *testutil.Cert) signer {
	return signer{"adbe.pkcs7.sha1", func(t *testing.T, signed []byte) []byte {
		sum := sha1.Sum(signed)
		data, err := pkcs7.NewSignedData(sum[:])
		if err != nil {
			t.Fatal(err)
		}
		data.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
		if err := data.AddSigner(cert.Certificate, cert.Key, pkcs7.SignerInfoConfig{}); err != nil {
			t.Fatal(err)
		}
		message, err := data.Finish()
		if err != nil {
			t.Fatal(err)
		}
		return message
	}}
}

// withIssuer puts the certificate of the issuer into the signature, on a national curve.
func withIssuer(cert, issuer *testutil.Cert) signer {
	return swapped(signer{"ETSI.CAdES.detached", func(t *testing.T, signed []byte) []byte {
		data, err := pkcs7.NewSignedData(signed)
		if err != nil {
			t.Fatal(err)
		}
		data.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
		if err := data.AddSigner(cert.Certificate, cert.Key, pkcs7.SignerInfoConfig{}); err != nil {
			t.Fatal(err)
		}
		data.AddCertificate(issuer.Certificate)
		data.Detach()
		message, err := data.Finish()
		if err != nil {
			t.Fatal(err)
		}
		return message
	}}, p256, sm2Curve)
}

// rsaSHA1 is the signature of adbe.x509.rsa_sha1, without CMS.
func rsaSHA1() signer {
	return signer{rsaFilter, func(t *testing.T, signed []byte) []byte {
		sum := sha1.Sum(signed)
		signature, err := rsa.SignPKCS1v15(nil, testutil.RSAKey(), crypto.SHA1, sum[:])
		if err != nil {
			t.Fatal(err)
		}
		contents, err := asn1.Marshal(signature)
		if err != nil {
			t.Fatal(err)
		}
		return contents
	}}
}

// tlv is one value of DER.
func tlv(t testing.TB, class, tag int, compound bool, parts ...[]byte) []byte {
	t.Helper()

	data, err := asn1.Marshal(asn1.RawValue{Class: class, Tag: tag, IsCompound: compound, Bytes: bytes.Join(parts, nil)})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// byKeyID is a signature that names its certificate by the identifier of the key. Another certificate
// comes first in it.
func byKeyID(t testing.TB, other, cert *testutil.Cert) []byte {
	t.Helper()

	der := func(value any) []byte {
		data, err := asn1.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	sequence := func(parts ...[]byte) []byte { return tlv(t, asn1.ClassUniversal, asn1.TagSequence, true, parts...) }
	set := func(parts ...[]byte) []byte { return tlv(t, asn1.ClassUniversal, asn1.TagSet, true, parts...) }
	tagged := func(parts ...[]byte) []byte { return tlv(t, asn1.ClassContextSpecific, 0, true, parts...) }
	info := sequence(
		der(3), tlv(t, asn1.ClassContextSpecific, 0, false, cert.SubjectKeyId),
		sequence(der(pkcs7.OIDDigestAlgorithmSHA256)), sequence(der(ecdsaWithSHA256)), der([]byte("signature")),
	)
	return sequence(der(pkcs7.OIDSignedData), tagged(sequence(
		der(1), set(), sequence(der(pkcs7.OIDData)), tagged(other.Raw, cert.Raw), set(info),
	)))
}

func byName(t *testing.T, report *Report, signer string) Signature {
	t.Helper()

	i := slices.IndexFunc(report.Signatures, func(s Signature) bool { return s.Signer == signer })
	if i < 0 {
		t.Fatalf("no signature of %q: %+v", signer, report)
	}
	return report.Signatures[i]
}

func TestVerify_Unverified(t *testing.T) {
	a := newAuthority(t)
	first := approve(t, contract(), a.issue("Alice", nil), nil)
	bob, clock := a.issue("Bob", nil), a.issue("Clock", testutil.ForTimestamps)
	rsaBob := testutil.NewCert("Bob", testutil.RSAKey(), a.Cert, nil)
	identified := testutil.NewCert("Bob", testutil.ECKey(elliptic.P256()), a.Cert, func(c *x509.Certificate) { c.SubjectKeyId = []byte("key of Bob") })

	for name, test := range map[string]struct {
		by      signer
		entries string
		rect    string
		signer  string
		// blind: there is no hash to compare, so a change of the signed bytes cannot be seen.
		blind bool
	}{
		"national signature algorithm": {by: swapped(person(bob), ecdsaWithSHA256, sm2WithSM3), signer: "Bob"},
		"national curve":               {by: swapped(person(bob), p256, sm2Curve), signer: "Bob"},
		"national curve of the issuer": {by: withIssuer(rsaBob, a.Cert), signer: "Bob"},
		"time stamp":                   {by: swapped(timeService(clock), ecdsaWithSHA256, sm2WithSM3), rect: "[0 0 0 0]", signer: "Clock"},
		"adbe.pkcs7.sha1":              {by: sha1Detached(bob), signer: "Bob"},
		"adbe.x509.rsa_sha1":           {by: rsaSHA1(), entries: fmt.Sprintf("/Cert <%x>", rsaBob.Raw), signer: "Bob"},
		"named by key identifier": {
			// without attributes there is no hash to compare
			by:     signer{"ETSI.CAdES.detached", func(t *testing.T, _ []byte) []byte { return byKeyID(t, a.Cert, identified) }},
			signer: "Bob", blind: true,
		},
		"unknown digest": {by: swapped(person(bob), pkcs7.OIDDigestAlgorithmSHA256, unknownDigest), signer: "Bob", blind: true},
	} {
		t.Run(name, func(t *testing.T) {
			signed := signWith(t, first, test.by, field{rect: test.rect, more: test.entries})
			report := mustCheck(t, signed, a.options(t))
			got := byName(t, report, test.signer)
			if report.Status != StatusUnverified || got.Integrity != CheckUnknown || got.Coverage != CheckPassed ||
				got.Trust != CheckUnknown || got.Revocation != CheckUnknown || got.Conclusion != indeterminate ||
				got.Level != "" || got.IssuedHere || got.Fingerprint == "" || got.SerialNumber == "" {
				t.Fatalf("report: %+v, want unverified", report)
			}

			// The signature of Alice fails too: the report says modified in any case.
			want := CheckFailed
			if test.blind {
				want = CheckUnknown
			}
			changed := bytes.Replace(signed, []byte("Contract"), []byte("Contrast"), 1)
			report = mustCheck(t, changed, a.options(t))
			if got := byName(t, report, test.signer); report.Status != StatusModified || got.Integrity != want {
				t.Fatalf("after a change: %+v, want modified and integrity %s", report, want)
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

// No panic on damaged signatures.
func TestReadMessage_Damaged(t *testing.T) {
	cert := ivan()
	for _, message := range [][]byte{person(cert).sign(t, []byte("something")), byKeyID(t, cert, cert)} {
		for i := range message {
			damaged := bytes.Clone(message)
			damaged[i] ^= 0xA5
			for _, contents := range [][]byte{message[:i], damaged} {
				if m, ok := readMessage(contents); ok {
					var s Signature
					s.describe(m.cert, "")
					m.signingTime()
				}
			}
		}
	}
}

// Some signing programs write BER: lengths that are not told in advance, and strings in pieces.
func TestReadMessage_BER(t *testing.T) {
	cert := ivan()
	var outer asn1.RawValue
	if _, err := asn1.Unmarshal(person(cert).sign(t, []byte("something")), &outer); err != nil {
		t.Fatal(err)
	}
	indefinite := append(append([]byte{0x30, 0x80}, outer.Bytes...), 0, 0)
	m, ok := readMessage(append(indefinite, make([]byte, 100)...)) // with the padding of /Contents
	if !ok || !bytes.Equal(m.cert.Raw, cert.Raw) {
		t.Fatalf("message: %+v, %t, want the certificate of the signer", m, ok)
	}

	pieces := []byte{0x24, 0x80, 0x04, 0x02, 'a', 'b', 0x04, 0x01, 'c', 0, 0}
	der, err := pkcs7.BER2DER(pieces)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(octets(der)); got != "abc" {
		t.Errorf("octets: %q, want abc", got)
	}
}
