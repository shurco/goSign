package verify

import (
	"encoding/asn1"
	"testing"

	"github.com/digitorus/pkcs7"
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
	carrying := func(count int) []byte {
		data, err := pkcs7.NewSignedData([]byte("signed"))
		if err != nil {
			t.Fatal(err)
		}
		if err := data.AddSigner(bob.Certificate, bob.Key, pkcs7.SignerInfoConfig{}); err != nil {
			t.Fatal(err)
		}
		for range count - 1 {
			data.AddCertificate(bob.Certificate)
		}
		der, err := data.Finish()
		if err != nil {
			t.Fatal(err)
		}
		return der
	}

	for count, want := range map[int]bool{64: true, 65: false} {
		der := carrying(count)
		message, err := pkcs7.Parse(der)
		if (err == nil) != want || want && len(message.Certificates) != count {
			t.Errorf("the library with %d certificates: %v, want read %t", count, err, want)
		}
		if _, ok := readMessage(der); ok != want {
			t.Errorf("%d certificates: read %t, want %t", count, ok, want)
		}
	}
}
