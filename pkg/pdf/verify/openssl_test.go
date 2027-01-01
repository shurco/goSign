package verify

// Signatures that Go does not make. OpenSSL has made the files in testdata, so another implementation
// checks the one here. To make them again:
//
//	go test ./pkg/pdf/verify -run TestVerify_OpenSSL -openssl

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/digitorus/pkcs7"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

var makeFixtures = flag.Bool("openssl", false, "write testdata with the openssl program")

// opensslCase is a signature that has to be checked.
type opensslCase struct {
	key  []string // what `openssl genpkey` gets for both keys
	sign []string // further options of `openssl cms`
}

var opensslCases = map[string]opensslCase{
	// The salt of OpenSSL is as long as the key allows, not as long as the hash.
	"pss":             {key: []string{"-algorithm", "RSA", "-pkeyopt", "rsa_keygen_bits:2048"}, sign: []string{"-keyopt", "rsa_padding_mode:pss"}},
	"brainpoolP256r1": {key: curveKey("brainpoolP256r1")},
	"brainpoolP384r1": {key: curveKey("brainpoolP384r1"), sign: []string{"-md", "sha384"}},
	"brainpoolP512r1": {key: curveKey("brainpoolP512r1"), sign: []string{"-md", "sha512"}},
}

func curveKey(curve string) []string {
	return []string{"-algorithm", "EC", "-pkeyopt", "ec_paramgen_curve:" + curve}
}

func TestVerify_OpenSSL(t *testing.T) {
	for name, c := range opensslCases {
		t.Run(name, func(t *testing.T) {
			if *makeFixtures {
				makeFixture(t, name, c)
			}
			signed, ca := readFixture(t, name+".pdf"), readFixture(t, name+".ca.der")
			root, err := pkcs7.ParseCertificate(ca)
			if err != nil {
				t.Fatal(err)
			}
			o := Options{Roots: x509.NewCertPool(), Now: time.Now(), Engine: testpdf.Engine(t)}
			o.Roots.AddCert(root)

			report := mustCheck(t, signed, o)
			got := byName(t, report, "Erika Mustermann")
			if report.Status != StatusUnconfirmed || got.Integrity != CheckPassed || got.Coverage != CheckPassed || got.Trust != CheckPassed {
				t.Fatalf("report: %+v, want unconfirmed: nobody tells about revocation", report)
			}
			report = mustCheck(t, bytes.Replace(signed, []byte("Contract"), []byte("Contrast"), 1), o)
			if got := byName(t, report, "Erika Mustermann"); report.Status != StatusModified || got.Integrity != CheckFailed {
				t.Errorf("after a change: %+v, want modified", report)
			}
		})
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// makeFixture makes an authority, a signer and a signed contract. The keys are thrown away.
func makeFixture(t *testing.T, name string, c opensslCase) {
	t.Helper()

	dir := t.TempDir()
	path := func(file string) string { return filepath.Join(dir, file) }
	openssl := func(args ...string) {
		t.Helper()
		if out, err := exec.CommandContext(t.Context(), "openssl", args...).CombinedOutput(); err != nil {
			t.Fatalf("openssl %v: %v\n%s", args, err, out)
		}
	}
	write := func(file string, data []byte) {
		t.Helper()
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(file string) []byte {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	for _, key := range []string{"ca.key", "leaf.key"} {
		openssl(append([]string{"genpkey", "-out", path(key)}, c.key...)...)
	}
	openssl("req", "-x509", "-new", "-key", path("ca.key"), "-sha256", "-days", "36500", "-subj", "/CN=Authority of OpenSSL/C=DE",
		"-addext", "keyUsage=critical,keyCertSign,cRLSign", "-out", path("ca.pem"))
	openssl("req", "-new", "-key", path("leaf.key"), "-subj", "/CN=Erika Mustermann/C=DE", "-out", path("leaf.csr"))
	write(path("leaf.ext"), []byte("keyUsage=critical,digitalSignature,nonRepudiation\nextendedKeyUsage=1.3.6.1.5.5.7.3.36\n"))
	openssl("x509", "-req", "-in", path("leaf.csr"), "-CA", path("ca.pem"), "-CAkey", path("ca.key"), "-set_serial", "4711",
		"-sha256", "-days", "36500", "-extfile", path("leaf.ext"), "-out", path("leaf.pem"))

	signed := signWith(t, contract(), signer{"ETSI.CAdES.detached", func(t *testing.T, signed []byte) []byte {
		write(path("signed"), signed)
		openssl(append([]string{"cms", "-sign", "-binary", "-cades", "-md", "sha256", "-in", path("signed"), "-signer", path("leaf.pem"),
			"-inkey", path("leaf.key"), "-certfile", path("ca.pem"), "-outform", "DER", "-out", path("signature")}, c.sign...)...)
		return read(path("signature"))
	}}, field{})

	block, _ := pem.Decode(read(path("ca.pem")))
	write(filepath.Join("testdata", name+".pdf"), signed)
	write(filepath.Join("testdata", name+".ca.der"), block.Bytes)
}
