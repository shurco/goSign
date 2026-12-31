package verify

import (
	"testing"

	"github.com/digitorus/pdfsign"
)

// The /Name is the word of whoever signed: the report tells whether the certificate says the same.
func TestDescribe_NameInCertificate(t *testing.T) {
	cert, ok := readCertificate(ivan().Raw)
	if !ok {
		t.Fatal("no certificate")
	}
	for name, want := range map[string]bool{
		"":                     true, // then it comes from the certificate
		"ИВАНОВ иван":          true, // the common name
		"Иванов Иван Иванович": true,
		"иван иванович ИВАНОВ": true,
		"Иванов":               false,
		"Петров Пётр":          false,
	} {
		var s Signature
		s.describe(cert, name)
		if s.NameInCertificate != want {
			t.Errorf("%q: name in certificate %t, want %t", name, s.NameInCertificate, want)
		}
	}
}

func TestVerify_NameOfAnother(t *testing.T) {
	a := newAuthority(t)
	signed := approve(t, contract(), a.issue("Mallory", nil), func(b *pdfsign.SignBuilder) { b.SignerName("The President") })
	report := mustCheck(t, signed, a.options(t))
	if got := report.Signatures[0]; report.Status != StatusValid || got.Name != "The President" || got.Signer != "Mallory" || got.NameInCertificate {
		t.Errorf("report: %+v, want a name that the certificate does not have", report)
	}
}
