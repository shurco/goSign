package verify

import (
	"bytes"
	"crypto"
	"encoding/hex"
	"io"
	"slices"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// bareKey signs with RSA like the software that leaves the NULL parameters out of the DigestInfo
// (SHA-256, RFC 4055 2.1). spoil changes the digest, so that the signature belongs to other data.
type bareKey struct {
	crypto.Signer
	spoil byte
}

func (k bareKey) Sign(random io.Reader, digest []byte, _ crypto.SignerOpts) ([]byte, error) {
	prefix, err := hex.DecodeString("302f300b06096086480165030402010420")
	if err != nil {
		return nil, err
	}
	digest = slices.Clone(digest)
	digest[0] ^= k.spoil
	return k.Signer.Sign(random, append(prefix, digest...), crypto.Hash(0))
}

func TestVerify_DigestInfoWithoutNull(t *testing.T) {
	a := newAuthority(t)
	alice := testutil.NewCert("Alice", testutil.RSAKey(), a.Cert, nil)
	approved := func(spoil byte) []byte {
		return approve(t, contract(), &testutil.Cert{Certificate: alice.Certificate, Key: bareKey{alice.Key, spoil}}, nil)
	}
	signed := approved(0)
	changed := bytes.Replace(signed, []byte("Contract"), []byte("Contrast"), 1)
	if bytes.Equal(signed, changed) {
		t.Fatal("nothing to change")
	}

	for name, test := range map[string]struct {
		file []byte
		want Check
	}{
		"untouched":            {signed, CheckPassed},
		"changed signed byte":  {changed, CheckFailed},
		"signature of nothing": {approved(1), CheckFailed},
	} {
		t.Run(name, func(t *testing.T) {
			report := mustCheck(t, test.file, a.options(t))
			if len(report.Signatures) != 1 || report.Signatures[0].Integrity != test.want {
				t.Fatalf("report: %+v, want integrity %s", report, test.want)
			}
		})
	}
}
