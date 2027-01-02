package testpdf

import (
	"bytes"
	"crypto/elliptic"
	"slices"
	"testing"

	"github.com/digitorus/pdfsign"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/sign"
)

// An attack that changes nothing would pass every test of the verification and show nothing.
func TestTestpdf_AttacksDiffer(t *testing.T) {
	cert := testutil.NewCert("Acme", testutil.ECKey(elliptic.P256()), nil, nil)
	e := Engine(t)
	sealed := func(file []byte) []byte {
		signed, err := sign.Seal(t.Context(), file, sign.Options{Signer: cert.Key, Cert: cert.Certificate, Name: "Seal"})
		if err != nil {
			t.Fatalf("seal: %v", err)
		}
		return signed
	}
	contract := Build(Page{W: 612, H: 792, Content: Line(72, 700, "Contract")})
	found := map[string]bool{}
	for _, c := range []struct {
		signed  []byte
		attacks func(testing.TB, []byte) map[string][]byte
	}{
		{sealed(contract), Attacks},
		{approved(t, contract, cert), Attacks},
		{sealed(Packed()), PackedAttacks},
	} {
		signed := c.signed
		before, err := Shown(t.Context(), e, signed)
		if err != nil {
			t.Fatalf("draw: %v", err)
		}
		for name, attacked := range c.attacks(t, signed) {
			found[name] = true
			if bytes.Equal(signed, attacked) {
				t.Errorf("%s: the bytes are the same", name)
			}
			after, err := Shown(t.Context(), e, attacked)
			differs := err != nil || !slices.EqualFunc(before, after, bytes.Equal)
			if differs != slices.Contains(changesPicture, name) {
				t.Errorf("%s: the picture differs = %t (%v), see changesPicture", name, differs, err)
			}
		}
	}
	for _, name := range changesPicture {
		if !found[name] {
			t.Errorf("%s is in changesPicture, but there is no such attack", name)
		}
	}
}

// approved adds a signature that allows others after it, unlike a seal.
func approved(t *testing.T, file []byte, cert *testutil.Cert) []byte {
	t.Helper()

	doc, err := pdfsign.Open(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	doc.Sign(cert.Key, cert.Certificate).Type(pdfsign.ApprovalSignature).Format(pdfsign.PAdES_B)
	var signed bytes.Buffer
	if _, err := doc.Write(&signed); err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signed.Bytes()
}
