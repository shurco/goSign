package sealing

import (
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/sign"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Ten first documents at the same time seal with one key.
func TestKeys_ConcurrentFirst(t *testing.T) {
	const calls = 10 // as many as the pool has connections
	k := newTestKeys(t)
	var waiting, checked sync.WaitGroup
	waiting.Add(calls)
	checked.Add(calls)
	k.newPrivate = func() (*rsa.PrivateKey, error) {
		waiting.Done()
		waiting.Wait() // all calls have found no key
		if held := k.pool.Stat().AcquiredConns(); held != 0 {
			t.Errorf("%d connections are held while the keys are made", held)
		}
		checked.Done()
		checked.Wait() // nobody goes on to store a key before the last check
		return testutil.RSAKey(), nil
	}

	fingerprints := make([]string, calls)
	var done sync.WaitGroup
	for i := range fingerprints {
		done.Go(func() {
			key, err := k.Active(t.Context(), owner.OrgID)
			if err != nil {
				t.Errorf("call %d: %v", i, err)
				return
			}
			fingerprints[i] = key.Fingerprint
		})
	}
	done.Wait()

	if got := slices.Compact(slices.Sorted(slices.Values(fingerprints))); len(got) != 1 || got[0] == "" {
		t.Errorf("keys = %v, want one", got)
	}
	if all, active := k.count(t); all != 1 || active != 1 {
		t.Errorf("%d keys, %d active, want one", all, active)
	}
}

// The only test that makes a real key.
func TestKeys_GeneratedCertificate(t *testing.T) {
	k := newTestKeys(t)
	k.Keys = NewKeys(k.pool, nil)
	name := strings.Repeat("Ж", 70)
	if _, err := k.pool.Exec(t.Context(), `UPDATE organization SET name = $2 WHERE id = $1`, owner.OrgID, name); err != nil {
		t.Fatal(err)
	}

	key, err := k.Active(t.Context(), owner.OrgID)
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	private, ok := key.Signer.(*rsa.PrivateKey)
	if !ok || private.N.BitLen() != 3072 || !sign.IsKeyOf(private, key.Cert) {
		t.Errorf("key = %T, want RSA 3072 of the certificate", key.Signer)
	}
	cert, short := key.Cert, strings.Repeat("Ж", 64)
	if cert.Subject.CommonName != short || !slices.Equal(cert.Subject.Organization, []string{short}) {
		t.Errorf("subject = %s, want the first 64 characters of the organization", cert.Subject)
	}
	if err := cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature); err != nil {
		t.Errorf("the certificate has not signed itself: %v", err)
	}
	if days := cert.NotAfter.Sub(cert.NotBefore).Hours() / 24; days < 3651 || days > 3655 {
		t.Errorf("valid from %s to %s, want ten years", cert.NotBefore, cert.NotAfter)
	}
	if cert.KeyUsage != x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment ||
		len(cert.UnknownExtKeyUsage) != 1 || !cert.UnknownExtKeyUsage[0].Equal(sign.DocumentSigning) || len(cert.ExtKeyUsage) != 0 {
		t.Errorf("usages = %v, %v, %v", cert.KeyUsage, cert.ExtKeyUsage, cert.UnknownExtKeyUsage)
	}
	if key.Fingerprint != fingerprint(cert) || len(key.Fingerprint) != 64 || len(key.Chain) != 0 {
		t.Errorf("fingerprint = %s, chain of %d", key.Fingerprint, len(key.Chain))
	}
}

func TestKeys_EncryptedAtRest(t *testing.T) {
	k := newTestKeys(t)
	k.generated(t)

	var stored, row string
	if err := k.pool.QueryRow(t.Context(), `SELECT private_key, to_jsonb(s)::text FROM signing_key s`).Scan(&stored, &row); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "enc:v1:") {
		t.Error("the private key is not encrypted")
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(testutil.RSAKey())
	if err != nil {
		t.Fatal(err)
	}
	for name, plain := range map[string]string{
		"base64": base64.StdEncoding.EncodeToString(pkcs8), "hex": hex.EncodeToString(pkcs8), "exponent": testutil.RSAKey().D.Text(16),
	} {
		if strings.Contains(row, plain) {
			t.Errorf("the row has the private key as %s", name)
		}
	}

	key, err := k.Active(t.Context(), owner.OrgID)
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	if !testutil.RSAKey().Equal(key.Signer) {
		t.Error("the stored key is another one")
	}
}

func TestKeys_ForeignOrg(t *testing.T) {
	k := newTestKeys(t)
	own := k.generated(t)

	if list, err := k.List(t.Context(), foreign.OrgID); err != nil || list == nil || len(list) != 0 {
		t.Errorf("list of another organization = %v, %v, want an empty one", list, err)
	}
	_, err := k.Activate(t.Context(), foreign, own.ID)
	wantRefusal(t, "activate", err, 404, webutil.CodeNotFound)
	_, err = k.Certificate(t.Context(), foreign.OrgID, own.ID)
	wantRefusal(t, "certificate", err, 404, webutil.CodeNotFound)

	key, err := k.Active(t.Context(), foreign.OrgID)
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	if key.Fingerprint == own.Fingerprint || k.active(t) != own.Fingerprint {
		t.Error("two organizations share a key, or the one has changed the other")
	}
}

func TestKeys_ActivateOld(t *testing.T) {
	k := newTestKeys(t)
	first, second := k.generated(t), k.generated(t)
	if got := k.active(t); got != second.Fingerprint {
		t.Errorf("active = %s, want the newest key", got)
	}

	back, err := k.Activate(t.Context(), owner, first.ID)
	if err != nil || !back.Active || k.active(t) != first.Fingerprint {
		t.Fatalf("activate: %+v, %v, want the first key", back, err)
	}
	if _, err := k.Activate(t.Context(), owner, first.ID); err != nil {
		t.Errorf("activate the active key: %v", err)
	}

	list, err := k.List(t.Context(), owner.OrgID)
	if err != nil || len(list) != 2 || list[0].ID != second.ID || list[0].Active || !list[1].Active {
		t.Errorf("list = %+v, %v, want the newest first and the oldest active", list, err)
	}
	for _, key := range []*KeyInfo{first, second} {
		if ours, err := k.IssuedHere(t.Context(), key.Fingerprint); err != nil || !ours {
			t.Errorf("%s: ours = %t, %v, want true for old and active keys", key.Fingerprint, ours, err)
		}
	}
	loaded := k.imported(t, pkcs12.Modern2023, testutil.NewCert("Acme", testutil.ECKey(elliptic.P256()), nil, nil))
	for name, fingerprint := range map[string]string{"loaded": loaded.Fingerprint, "unknown": strings.Repeat("0", 64)} {
		if ours, err := k.IssuedHere(t.Context(), fingerprint); err != nil || ours {
			t.Errorf("%s certificate: ours = %t, %v, want false", name, ours, err)
		}
	}
}

func TestKeys_ExpiredGenerated(t *testing.T) {
	k := newTestKeys(t)
	old := k.generated(t)
	k.clock = old.NotAfter
	if got := k.active(t); got != old.Fingerprint {
		t.Errorf("active = %s, want the key until its last second", got)
	}

	k.clock = old.NotAfter.AddDate(0, 0, 1)
	replaced := k.active(t)
	if replaced == old.Fingerprint || k.active(t) != replaced {
		t.Error("the expired key is not replaced by one new key")
	}
	if all, active := k.count(t); all != 2 || active != 1 {
		t.Errorf("%d keys, %d active, want the old one and an active one", all, active)
	}
	_, err := k.Activate(t.Context(), owner, old.ID)
	wantRefusal(t, "activate the expired key", err, 422, webutil.CodeSigningKeyExpired)
	if k.active(t) != replaced {
		t.Error("a refused change has ended the active key")
	}
}

// Nobody gets a self-signed certificate instead of the one that they have loaded.
func TestKeys_ExpiredImported(t *testing.T) {
	k := newTestKeys(t)
	k.generated(t)
	loaded := k.imported(t, modern, testutil.NewCert("Acme", testutil.RSAKey(), nil, nil))

	k.clock = loaded.NotAfter.AddDate(0, 0, 1)
	key, err := k.Active(t.Context(), owner.OrgID)
	if key != nil || !errors.Is(err, ErrKeyExpired) {
		t.Fatalf("active = %v, %v, want ErrKeyExpired", key, err)
	}
	wantRefusal(t, "active", err, 422, webutil.CodeSigningKeyExpired)
	if all, active := k.count(t); all != 2 || active != 1 {
		t.Errorf("%d keys, %d active, want no new key", all, active)
	}

	made := k.generated(t) // the way out
	if k.active(t) != made.Fingerprint {
		t.Error("the new key does not seal")
	}
}

func TestKeys_Certificate(t *testing.T) {
	k := newTestKeys(t)
	issuer := testutil.NewCA("Issuer", testutil.NewCA("Root", nil))
	cert := testutil.NewCert("Acme", testutil.RSAKey(), issuer, nil)
	loaded := k.imported(t, modern, cert, issuer)

	text, err := k.Certificate(t.Context(), owner.OrgID, loaded.ID)
	if err != nil {
		t.Fatalf("certificate: %v", err)
	}
	for _, want := range []*testutil.Cert{cert, issuer} {
		block, rest := pem.Decode(text)
		if block == nil || block.Type != "CERTIFICATE" || !slices.Equal(block.Bytes, want.Raw) {
			t.Fatalf("PEM has no certificate of %s in its place", want.Subject)
		}
		text = rest
	}
	if len(text) != 0 {
		t.Errorf("%d bytes after the certificates", len(text))
	}
}
