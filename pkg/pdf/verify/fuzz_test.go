package verify

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// Run it: go test -run '^$' -fuzz '^FuzzVerify$' -fuzztime 60s -fuzzminimizetime 10x ./pkg/pdf/verify

// fuzzSigner is the same self-signed certificate in every process: one process of the fuzzer makes the
// seeds, others check what comes from them and have to trust the same root. Trusted and its own issuer,
// it gives valid without a request about revocation.
func fuzzSigner(t testing.TB) *testutil.Cert {
	t.Helper()

	scalar := sha256.Sum256([]byte("Firmisto: the key of FuzzVerify"))
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), scalar[:])
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Fuzz"},
		NotBefore:             time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:              time.Date(2126, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		UnknownExtKeyUsage:    []asn1.ObjectIdentifier{{1, 3, 6, 1, 5, 5, 7, 3, 36}}, // document signing
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(nil, template, template, key.Public(), key) // nil: the same signature every time
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &testutil.Cert{Certificate: cert, Key: key}
}

// No panic, only known errors, and nothing but what was signed is ever valid.
func FuzzVerify(f *testing.F) {
	alice := fuzzSigner(f)
	roots := x509.NewCertPool()
	roots.AddCert(alice.Certificate)
	o := Options{Roots: roots, Now: time.Now(), Engine: testpdf.FuzzEngine(f)}
	setup := o
	setup.Engine = testpdf.Engine(f) // a slow machine must not fail the check of the seeds

	var signedPictures [][][]byte
	for _, base := range [][]byte{contract(), testpdf.Packed()} {
		pictures, err := testpdf.Shown(f.Context(), setup.Engine, base)
		if err != nil {
			f.Fatalf("draw: %v", err)
		}
		signedPictures = append(signedPictures, pictures)
	}

	sealed, approved, packed := seal(f, contract(), alice), approve(f, contract(), alice, nil), seal(f, testpdf.Packed(), alice)
	for _, file := range [][]byte{sealed, approved, packed} {
		if report, err := Document(f.Context(), file, setup); err != nil || report.Status != StatusValid {
			f.Fatalf("a signed seed: %+v, %v, want valid, or the test proves nothing", report, err)
		}
		f.Add(file)
	}
	// Signatures that nothing here can check: of a national algorithm, and without the range too.
	hexOf := func(id asn1.ObjectIdentifier) []byte {
		der, _ := asn1.Marshal(id)
		return []byte(hex.EncodeToString(der))
	}
	national := bytes.ReplaceAll(sealed, hexOf(ecdsaWithSHA256), hexOf(sm2WithSM3))
	f.Add(national)
	f.Add(bytes.Replace(national, []byte("/ByteRange"), []byte("/ByteRangX"), 1))
	for _, file := range testpdf.Seeds() {
		f.Add(file)
	}
	for _, attacks := range []map[string][]byte{
		testpdf.Attacks(f, sealed), testpdf.Attacks(f, approved), testpdf.PackedAttacks(f, packed),
	} {
		for _, file := range attacks {
			f.Add(file)
		}
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		report, err := Document(t.Context(), data, o)
		if err != nil {
			if !errors.Is(err, ErrNotPDF) && !errors.Is(err, ErrTooLarge) {
				t.Fatalf("unknown error: %v", err)
			}
			return
		}
		if report.Pages > testpdf.FuzzLimits.MaxPages {
			t.Fatalf("%d pages", report.Pages)
		}
		if report.Status != StatusValid {
			return
		}
		pictures, err := testpdf.Shown(t.Context(), o.Engine, data)
		if errors.Is(err, engine.ErrTimeout) {
			return
		}
		same := func(signed [][]byte) bool { return slices.EqualFunc(signed, pictures, bytes.Equal) }
		if err != nil || !slices.ContainsFunc(signedPictures, same) {
			t.Fatalf("valid, but it does not show what was signed: %+v, %v", report, err)
		}
	})
}
