package sign

import (
	"bytes"
	"crypto"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

func TestSeal_Pdfsig(t *testing.T) {
	for name, file := range map[string][]byte{"Letter": contract(), "Cyrillic": cyrillic(t)} {
		report := pdfsig(t, mustSeal(t, file, ecOptions()))
		for _, want := range []string{"Signature is Valid", "Total document signed", "ETSI.CAdES.detached", "ООО Ромашка"} {
			if !strings.Contains(report, want) {
				t.Errorf("%s: pdfsig says %s, want %q", name, report, want)
			}
		}
		if strings.Contains(report, "Signature #2") {
			t.Errorf("%s: pdfsig says %s, want one signature", name, report)
		}
	}
}

func TestSeal_Prefix(t *testing.T) {
	data := contract()
	o := ecOptions()
	sealed := mustSeal(t, data, o)
	if !bytes.HasPrefix(sealed, data) {
		t.Error("the seal has changed the file")
	}
	added := string(sealed[len(data):])
	for _, want := range []string{"/TransformMethod /DocMDP", "/P 1", "/SubFilter /ETSI.CAdES.detached", "/Perms"} {
		if !strings.Contains(added, want) {
			t.Errorf("the signature has no %s", want)
		}
	}
	for _, unwanted := range []string{"/Location", "/ContactInfo"} {
		if strings.Contains(added, unwanted) {
			t.Errorf("the signature has %s", unwanted)
		}
	}
	if signature := check(sealed); signature == nil || signature.SignerName != o.Name || signature.Reason != o.Reason {
		t.Errorf("signature = %+v, want the name and the reason", signature)
	}
}

// Every change of a sealed file is found, wherever it is. The file is small, so more than every
// hundredth byte is tried.
func TestSeal_AnyByte(t *testing.T) {
	o := ecOptions()
	sealed := mustSeal(t, contract(), o)
	if !isValid(sealed, o.Cert) {
		t.Fatal("the sealed file is not valid")
	}

	start, end, der := contents(t, sealed)
	place := func(offset int) int { return start + 2*offset } // of a byte of the signature
	certificate := bytes.Index(der, o.Cert.Raw)
	version := certificate + len(o.Cert.Raw) + bytes.Index(der[certificate+len(o.Cert.Raw):], []byte{2, 1, 1}) + 2
	unsigned := func(i int) bool { // what CMS itself does not sign, so that nobody can find a change of it
		padding := i >= place(len(der)) && i < end
		header := i >= start && i < place(certificate) // repeats the algorithm
		signerVersion := i >= place(version) && i < place(version+1)
		return padding || header || signerVersion
	}

	tried := 0
	for i := 0; i < len(sealed); i += 17 {
		if unsigned(i) {
			continue
		}
		tried++
		changed := bytes.Clone(sealed)
		switch {
		case i < start || i >= end:
			changed[i] ^= 1
		case changed[i] == '0': // another digit: with ^ 1 a letter could stay the same digit or be none
			changed[i] = '1'
		default:
			changed[i] = '0'
		}
		if isValid(changed, o.Cert) {
			t.Errorf("byte %d changed from %q to %q: the file is still valid", i, sealed[i], changed[i])
		}
	}
	if tried < 100 {
		t.Errorf("%d bytes were tried, want at least 100", tried)
	}
}

func TestSeal_ECDSAAndRSA(t *testing.T) {
	for name, key := range map[string]crypto.Signer{
		"RSA":   testutil.RSAKey(),
		"P-256": testutil.ECKey(elliptic.P256()),
		"P-384": testutil.ECKey(elliptic.P384()),
		"P-521": testutil.ECKey(elliptic.P521()),
	} {
		o := options(key)
		if !isValid(mustSeal(t, contract(), o), o.Cert) {
			t.Errorf("%s: the sealed file is not valid", name)
		}
	}
}

func TestSeal_SecondSignature(t *testing.T) {
	o := ecOptions()
	sealed := mustSeal(t, contract(), o)
	if again, err := Seal(t.Context(), sealed, o); err == nil || again != nil {
		t.Errorf("a sealed file: %d bytes, %v, want an error", len(again), err)
	}
}

// The library makes room for the signature before it knows its length.
func TestSeal_LongChain(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		t.Fatal(err)
	}
	var (
		issuer *testutil.Cert
		chain  []*x509.Certificate // the issuer of the certificate first
	)
	for i := range 6 {
		issuer = testutil.NewCA(strings.Repeat("A long name of an authority ", 8)+string(rune('A'+i)), issuer)
		chain = append([]*x509.Certificate{issuer.Certificate}, chain...)
	}
	o := options(key)
	o.Cert, o.Chain = testutil.NewCert("ООО Ромашка", key, issuer, nil).Certificate, chain[:len(chain)-1] // without the root

	sealed := mustSeal(t, contract(), o)
	if !isValid(sealed, o.Cert) {
		t.Error("the sealed file is not valid")
	}
	if got := len(signedData(t, sealed).Certificates); got != 6 {
		t.Errorf("%d certificates in the signature, want its own and 5 issuers", got)
	}
}

func TestSeal_BadOptions(t *testing.T) {
	good := ecOptions()
	noKey, noCert, otherKey := good, good, good
	noKey.Signer, noCert.Cert, otherKey.Signer = nil, nil, testutil.ECKey(elliptic.P256())
	for name, o := range map[string]Options{"no key": noKey, "no certificate": noCert, "another key": otherKey} {
		if sealed, err := Seal(t.Context(), contract(), o); err == nil || sealed != nil {
			t.Errorf("%s: %d bytes, %v, want an error", name, len(sealed), err)
		}
	}
	if sealed, err := Seal(t.Context(), []byte("no PDF"), good); err == nil || sealed != nil {
		t.Errorf("no PDF: %d bytes, %v, want an error", len(sealed), err)
	}
}

// Files for the DSS of the European Commission, which tells their PAdES level. It runs outside, see
// scripts/dss/run.sh.
func TestSeal_FilesForDSS(t *testing.T) {
	dir := os.Getenv("FIRMISTO_DSS_DIR")
	if dir == "" {
		t.Skip("FIRMISTO_DSS_DIR is not set")
	}
	bT := options(testutil.RSAKey())
	bT.TSA = &TSA{URL: testutil.NewTSA(t, nil)}
	sealed := mustSeal(t, contract(), ecOptions())
	// One letter of the signed bytes is another one: DSS has to refuse this file.
	broken := bytes.Replace(sealed, []byte("(Contract)"), []byte("(Contrakt)"), 1)
	if bytes.Equal(sealed, broken) {
		t.Fatal("there is nothing to break")
	}
	for name, file := range map[string][]byte{
		"broken.pdf":   broken,
		"b-b.pdf":      sealed,
		"letter.pdf":   mustSeal(t, contract(), options(testutil.RSAKey())),
		"cyrillic.pdf": mustSeal(t, cyrillic(t), options(testutil.RSAKey())),
		"b-t.pdf":      mustSeal(t, contract(), bT),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), file, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
