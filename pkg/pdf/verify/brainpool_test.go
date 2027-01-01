package verify

// The keys of RFC 5639. crypto/x509 reads and makes none, so the certificates are those of openssl_test.go.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"testing"
	"time"

	"github.com/digitorus/pkcs7"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

var (
	brainpoolP256r1 = asn1.ObjectIdentifier{1, 3, 36, 3, 3, 2, 8, 1, 1, 7}
	brainpoolP256t1 = asn1.ObjectIdentifier{1, 3, 36, 3, 3, 2, 8, 1, 1, 8} // twisted, not taken
)

func TestParseCertificate_Brainpool(t *testing.T) {
	der := readFixture(t, "brainpoolP256r1.ca.der")
	given := bytes.Clone(der)
	cert, err := pkcs7.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	// Every part is as it was written: signatures are checked over these bytes, and issuers found by them.
	key, ok := cert.PublicKey.(*ecdsa.PublicKey)
	algorithm, _ := asn1.Marshal(ellipticKey)
	if !bytes.Equal(der, given) || !bytes.Equal(cert.Raw, der) || !bytes.Contains(der, cert.RawTBSCertificate) ||
		!bytes.Contains(cert.RawSubjectPublicKeyInfo, algorithm) || cert.PublicKeyAlgorithm != x509.ECDSA ||
		!ok || key.Curve.Params().Name != "brainpoolP256r1" {
		t.Fatalf("certificate: %v %T", cert.PublicKeyAlgorithm, cert.PublicKey)
	}
	if err := cert.CheckSignatureFrom(cert); err != nil {
		t.Errorf("its own signature: %v", err)
	}
	other, err := pkcs7.ParseCertificate(readFixture(t, "brainpoolP384r1.ca.der"))
	if err != nil {
		t.Fatal(err)
	}
	if other.CheckSignatureFrom(cert) == nil {
		t.Error("the signature of another authority passes")
	}

	offCurve := bytes.Clone(der)
	offCurve[bytes.Index(der, cert.RawSubjectPublicKeyInfo)+len(cert.RawSubjectPublicKeyInfo)-1] ^= 1
	for name, broken := range map[string][]byte{
		"point off the curve": offCurve,
		"twisted curve":       swap(t, der, brainpoolP256r1, brainpoolP256t1),
		"more bytes":          append(bytes.Clone(der), 0),
		"nothing":             nil,
	} {
		if _, err := pkcs7.ParseCertificate(broken); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	for i := range der { // no panic
		damaged := bytes.Clone(der)
		damaged[i] ^= 0xA5
		_, _ = pkcs7.ParseCertificate(damaged)
		_, _ = pkcs7.ParseCertificate(der[:i])
	}

	nist := testutil.NewCert("NIST", testutil.ECKey(elliptic.P256()), nil, nil)
	if got, err := pkcs7.ParseCertificate(nist.Raw); err != nil || !got.Equal(nist.Certificate) {
		t.Errorf("another certificate: %v", err)
	}
}

func TestVerify_Brainpool(t *testing.T) {
	signed := readFixture(t, "brainpoolP256r1.pdf")
	roots := func(fixture string) *x509.CertPool {
		cert, err := pkcs7.ParseCertificate(readFixture(t, fixture+".ca.der"))
		if err != nil {
			t.Fatal(err)
		}
		pool := x509.NewCertPool()
		pool.AddCert(cert)
		return pool
	}
	o := Options{Roots: roots("brainpoolP256r1"), Now: time.Now(), Engine: testpdf.Engine(t)}
	// inContents replaces bytes of the signature, which the signature itself does not cover.
	inContents := func(old, now []byte) []byte {
		changed := bytes.ReplaceAll(signed, []byte(hex.EncodeToString(old)), []byte(hex.EncodeToString(now)))
		if bytes.Equal(changed, signed) {
			t.Fatalf("the signature has no %x", old)
		}
		return changed
	}
	check := func(name string, file []byte, o Options, status Status, integrity Check) {
		t.Helper()
		report := mustCheck(t, file, o)
		if got := byName(t, report, "Erika Mustermann"); report.Status != status || got.Integrity != integrity {
			t.Errorf("%s: %+v, want %s and integrity %s", name, report, status, integrity)
		}
	}

	other := o
	other.Roots = roots("brainpoolP384r1")
	check("another authority", signed, other, StatusUntrusted, CheckPassed)

	r1, _ := asn1.Marshal(brainpoolP256r1)
	t1, _ := asn1.Marshal(brainpoolP256t1)
	twisted := inContents(r1, t1)
	check("twisted curve", twisted, o, StatusUnverified, CheckUnknown)
	check("twisted curve, changed", bytes.Replace(twisted, []byte("Contract"), []byte("Contrast"), 1), o, StatusModified, CheckFailed)

	contents := rootOf(t, signed).Key("AcroForm").Key("Fields").Index(0).Key("V").Key("Contents")
	message, ok := readMessage([]byte(contents.RawString()))
	if !ok {
		t.Fatal("no signer")
	}
	key := message.cert.TBS.PublicKey.FullBytes
	damaged := bytes.Clone(key)
	damaged[len(damaged)-1] ^= 1
	check("damaged key", inContents(key, damaged), o, StatusModified, CheckFailed)
}
