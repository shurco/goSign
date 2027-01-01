package verify

import (
	"encoding/asn1"
	"errors"
	"testing"

	"github.com/digitorus/pkcs7"

	"github.com/shurco/firmisto/internal/testutil"
)

// The reader of BER copies the content at every level: depth times size is what it takes in memory.
func TestBER2DER_Nesting(t *testing.T) {
	nested := []byte{0x05, 0x00}
	for range 40 {
		nested = tlv(t, asn1.ClassUniversal, asn1.TagSequence, true, nested)
	}
	if _, err := pkcs7.BER2DER(nested); err == nil {
		t.Error("40 levels are read")
	}
}

// A signature over the limit is read neither here nor by the library, which would accept this one.
func TestVerify_HugeSignature(t *testing.T) {
	a := newAuthority(t)
	bob := a.issue("Bob", nil)
	padded := signer{"ETSI.CAdES.detached", func(t *testing.T, signed []byte) []byte {
		return append(person(bob).sign(t, signed), make([]byte, 4<<20)...)
	}}
	first := approve(t, contract(), a.issue("Alice", nil), nil)
	report := mustCheck(t, signWith(t, first, padded, field{room: 9 << 20}), a.options(t))
	if len(report.Signatures) != 2 {
		t.Fatalf("report: %+v, want two signatures", report)
	}
	if got := report.Signatures[1]; report.Status != StatusModified || got.Integrity != CheckFailed || got.Signer != "" {
		t.Errorf("report: %+v, want modified without a signer", report)
	}
}

// The library builds a chain for every certificate of a signature, so their number is bounded. The
// parser of the library also reads the time stamps.
func TestVerify_ManyCertificates(t *testing.T) {
	bob := newAuthority(t).issue("Bob", nil)
	for count, want := range map[int]bool{64: true, 65: false} {
		der := crowded(t, []byte("signed"), bob, count, 0)
		message, err := pkcs7.Parse(der)
		if (err == nil) != want || want && len(message.Certificates) != count {
			t.Errorf("the library with %d certificates: %v, want read %t", count, err, want)
		}
		if _, ok := readMessage(der); ok != want {
			t.Errorf("%d certificates: read %t, want %t", count, ok, want)
		}
	}
}

// crowded is a detached signature with so many certificates and, if stamped is not zero, a time stamp with
// that many.
func crowded(t *testing.T, signed []byte, cert *testutil.Cert, own, stamped int) []byte {
	t.Helper()

	data, err := pkcs7.NewSignedData(signed)
	if err != nil {
		t.Fatal(err)
	}
	data.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
	if err := data.AddSigner(cert.Certificate, cert.Key, pkcs7.SignerInfoConfig{}); err != nil {
		t.Fatal(err)
	}
	for range own - 1 {
		data.AddCertificate(cert.Certificate)
	}
	if stamped > 0 {
		token := asn1.RawValue{FullBytes: crowded(t, []byte("time"), cert, stamped, 0)}
		timeStamp := pkcs7.Attribute{Type: timeStampToken, Value: token}
		if err := data.GetSignedData().SignerInfos[0].SetUnauthenticatedAttributes([]pkcs7.Attribute{timeStamp}); err != nil {
			t.Fatal(err)
		}
	}
	data.Detach()
	message, err := data.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return message
}

// The limit is for the whole document: the chains of many signatures add up. Time stamps and signatures
// that the form has lost count too.
func TestVerify_CertificatesOfDocument(t *testing.T) {
	a := newAuthority(t)
	bob, alice := newAuthority(t).issue("Bob", nil), a.issue("Alice", nil)
	carrying := func(own, stamped int) signer {
		return signer{"ETSI.CAdES.detached", func(t *testing.T, signed []byte) []byte {
			return crowded(t, signed, bob, own, stamped)
		}}
	}
	room := field{room: 200_000}
	full := signWith(t, signWith(t, contract(), carrying(64, 0), room), carrying(32, 32), room)
	if report := mustCheck(t, full, a.options(t)); len(report.Signatures) != 2 {
		t.Fatalf("128 certificates: %+v, want two signatures", report)
	}

	over := signWith(t, full, person(alice), field{}) // it takes the second signature out of the form
	if report, err := Document(t.Context(), over, a.options(t)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("129 certificates: %+v, %v, want too large", report, err)
	}
	// A chain is built before its certificates are asked about.
	if count := a.requests.Load(); count != 0 {
		t.Errorf("%d requests about the signer whose certificate goes over the limit", count)
	}
}
