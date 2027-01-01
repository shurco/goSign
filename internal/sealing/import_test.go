package sealing

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/asn1"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const filePassword = "пароль 1"

var (
	modern = pkcs12.Modern2023 // AES and SHA-256, as OpenSSL 3 writes
	legacy = pkcs12.LegacyDES  // 3DES and SHA-1, as older programs write
)

func p12File(t *testing.T, encoder *pkcs12.Encoder, key crypto.Signer, cert *testutil.Cert, others ...*testutil.Cert) []byte {
	t.Helper()

	var certs []*x509.Certificate
	for _, other := range others {
		certs = append(certs, other.Certificate)
	}
	file, err := encoder.Encode(key, cert.Certificate, certs, filePassword)
	if err != nil {
		t.Fatalf("make a PKCS#12 file: %v", err)
	}
	return file
}

func (k *testKeys) imported(t *testing.T, encoder *pkcs12.Encoder, cert *testutil.Cert, others ...*testutil.Cert) *KeyInfo {
	t.Helper()

	info, err := k.Import(t.Context(), owner, p12File(t, encoder, cert.Key, cert, others...), filePassword, "Contracts")
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	return info
}

func TestKeys_ImportMatrix(t *testing.T) {
	k := newTestKeys(t)
	root := testutil.NewCA("Root", nil)
	first := testutil.NewCA("First", root)
	second := testutil.NewCA("Second", first)
	stranger := testutil.NewCA("Stranger", root)

	for _, tt := range []struct {
		name    string
		encoder *pkcs12.Encoder
		key     crypto.Signer
	}{
		{"AES, RSA", modern, testutil.RSAKey()},
		{"3DES, RSA", legacy, testutil.RSAKey()},
		{"AES, ECDSA", modern, testutil.ECKey(elliptic.P256())},
	} {
		t.Run(tt.name, func(t *testing.T) {
			alone := testutil.NewCert("Acme", tt.key, nil, nil)
			chained := testutil.NewCert("Acme", tt.key, second, nil)
			for _, c := range []struct {
				name  string
				cert  *testutil.Cert
				info  *KeyInfo
				chain []*testutil.Cert
			}{
				{"without a chain", alone, k.imported(t, tt.encoder, alone), nil},
				{"with a chain", chained, k.imported(t, tt.encoder, chained, root, first, stranger, second), []*testutil.Cert{second, first}},
			} {
				if c.info.Kind != "imported" || c.info.Name != "Contracts" || !c.info.Active || c.info.Fingerprint != fingerprint(c.cert.Certificate) ||
					c.info.Subject != "CN=Acme" || c.info.Issuer != c.cert.Issuer.String() || !c.info.NotAfter.Equal(c.cert.NotAfter) {
					t.Errorf("%s: %+v", c.name, c.info)
				}
				if _, err := k.Activate(t.Context(), owner, c.info.ID); err != nil {
					t.Fatalf("%s: activate: %v", c.name, err)
				}
				key, err := k.Active(t.Context(), owner.OrgID)
				if err != nil {
					t.Fatalf("%s: active key: %v", c.name, err)
				}
				if !key.Cert.Equal(c.cert.Certificate) || !tt.key.Public().(interface{ Equal(crypto.PublicKey) bool }).Equal(key.Signer.Public()) {
					t.Errorf("%s: another key or certificate is stored", c.name)
				}
				if len(key.Chain) != len(c.chain) {
					t.Fatalf("%s: chain of %d, want %d", c.name, len(key.Chain), len(c.chain))
				}
				for i, want := range c.chain {
					if !key.Chain[i].Equal(want.Certificate) {
						t.Errorf("%s: chain[%d] = %s, want %s", c.name, i, key.Chain[i].Subject, want.Subject)
					}
				}
			}
		})
	}
}

// The certificate of the key may be anywhere in the file.
func TestKeys_ImportCertificateLast(t *testing.T) {
	k := newTestKeys(t)
	issuer := testutil.NewCA("Issuer", nil)
	cert := testutil.NewCert("Acme", testutil.RSAKey(), issuer, nil)

	info, err := k.Import(t.Context(), owner, p12File(t, modern, cert.Key, issuer, cert), filePassword, "")
	if err != nil || info.Fingerprint != fingerprint(cert.Certificate) {
		t.Errorf("import = %+v, %v, want the certificate of the key", info, err)
	}
}

func TestKeys_ImportRefusals(t *testing.T) {
	k := newTestKeys(t)
	before := k.generated(t)

	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	_, edwards, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	good := testutil.NewCert("Acme", testutil.RSAKey(), nil, nil)
	goodFile := p12File(t, modern, good.Key, good)
	onlyCert, err := modern.EncodeTrustStore([]*x509.Certificate{good.Certificate}, filePassword)
	if err != nil {
		t.Fatal(err)
	}
	with := func(key crypto.Signer, edit func(*x509.Certificate)) []byte {
		cert := testutil.NewCert("Acme", key, nil, edit)
		return p12File(t, modern, key, cert)
	}

	for _, tt := range []struct {
		name     string
		file     []byte
		password string
		code     string
	}{
		{"wrong password", goodFile, "wrong", webutil.CodeKeyPasswordWrong},
		{"no password", goodFile, "", webutil.CodeKeyPasswordWrong},
		{"wrong password, 3DES", p12File(t, legacy, good.Key, good), "wrong", webutil.CodeKeyPasswordWrong},
		{"cut file", goodFile[:len(goodFile)/2], filePassword, webutil.CodeKeyFileInvalid},
		{"no PKCS#12", []byte("-----BEGIN CERTIFICATE-----"), filePassword, webutil.CodeKeyFileInvalid},
		{"empty", nil, filePassword, webutil.CodeKeyFileInvalid},
		{"no private key", onlyCert, filePassword, webutil.CodeKeyMissing},
		{"key of another certificate", p12File(t, modern, testutil.ECKey(elliptic.P256()), good), filePassword, webutil.CodeKeyMissing},
		{"expired", with(good.Key, func(c *x509.Certificate) {
			c.NotBefore, c.NotAfter = k.clock.AddDate(-2, 0, 0), k.clock.AddDate(-1, 0, 0)
		}),
			filePassword, webutil.CodeCertExpired},
		{"not yet valid", with(good.Key, func(c *x509.Certificate) { c.NotBefore = k.clock.AddDate(0, 0, 1) }), filePassword, webutil.CodeCertNotYetValid},
		{"for a website", with(good.Key, func(c *x509.Certificate) {
			c.UnknownExtKeyUsage, c.ExtKeyUsage = nil, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		}), filePassword, webutil.CodeCertNotForSigning},
		{"for encryption", with(good.Key, func(c *x509.Certificate) { c.KeyUsage = x509.KeyUsageKeyEncipherment }), filePassword, webutil.CodeCertNotForSigning},
		{"RSA 1024", with(weak, nil), filePassword, webutil.CodeKeyTooWeak},
		{"P-224", with(testutil.ECKey(elliptic.P224()), nil), filePassword, webutil.CodeKeyTooWeak},
		{"Ed25519", with(edwards, nil), filePassword, webutil.CodeKeyTooWeak},
	} {
		info, err := k.Import(t.Context(), owner, tt.file, tt.password, "")
		if info != nil {
			t.Errorf("%s: %+v, want a refusal", tt.name, info)
		}
		wantRefusal(t, tt.name, err, 422, tt.code)
	}
	if all, _ := k.count(t); all != 1 || k.active(t) != before.Fingerprint {
		t.Error("a refused file has changed the keys")
	}
}

func TestKeys_ImportUsages(t *testing.T) {
	k := newTestKeys(t)
	for name, edit := range map[string]func(*x509.Certificate){
		"none": func(c *x509.Certificate) { c.KeyUsage, c.UnknownExtKeyUsage = 0, nil },
		"email": func(c *x509.Certificate) {
			c.UnknownExtKeyUsage, c.ExtKeyUsage = nil, []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection}
		},
		"any": func(c *x509.Certificate) {
			c.UnknownExtKeyUsage, c.ExtKeyUsage = nil, []x509.ExtKeyUsage{x509.ExtKeyUsageAny}
		},
		"Adobe": func(c *x509.Certificate) {
			c.UnknownExtKeyUsage = []asn1.ObjectIdentifier{{1, 2, 840, 113583, 1, 1, 5}}
		},
		"Microsoft and website": func(c *x509.Certificate) {
			c.UnknownExtKeyUsage = []asn1.ObjectIdentifier{{1, 3, 6, 1, 4, 1, 311, 10, 3, 12}}
			c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		},
		"content commitment": func(c *x509.Certificate) { c.KeyUsage = x509.KeyUsageContentCommitment },
	} {
		cert := testutil.NewCert("Acme", testutil.RSAKey(), nil, edit)
		if _, err := k.Import(t.Context(), owner, p12File(t, modern, cert.Key, cert), filePassword, ""); err != nil {
			t.Errorf("%s: %v, want the key", name, err)
		}
	}
}

// A file that finds no place waits and then gets an answer. A place that was used is free again.
func TestReadKeyFile_Busy(t *testing.T) {
	for range cap(readers) {
		readers <- struct{}{}
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Now())
	defer cancel()
	if _, err := readKeyFile(ctx, nil, ""); err != errReadersBusy {
		t.Errorf("read = %v, want %v", err, errReadersBusy)
	}
	for range cap(readers) {
		<-readers
	}
	for range cap(readers) + 1 {
		if _, err := readKeyFile(t.Context(), nil, ""); err != errKeyFile {
			t.Errorf("read = %v, want %v", err, errKeyFile)
		}
	}
}
