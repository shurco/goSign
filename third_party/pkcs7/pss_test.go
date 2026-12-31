package pkcs7

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math"
	"testing"
)

func pssIdentifier(t *testing.T, edit func(*pssParameters)) pkix.AlgorithmIdentifier {
	t.Helper()

	der := func(value any) asn1.RawValue {
		data, err := asn1.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return asn1.RawValue{FullBytes: data}
	}
	hash := pkix.AlgorithmIdentifier{Algorithm: OIDDigestAlgorithmSHA256, Parameters: asn1.NullRawValue}
	parameters := pssParameters{Hash: hash, MGF: pkix.AlgorithmIdentifier{Algorithm: oidMGF1, Parameters: der(hash)}, Salt: 32, Trailer: 1}
	if edit != nil {
		edit(&parameters)
	}
	return pkix.AlgorithmIdentifier{Algorithm: OIDEncryptionAlgorithmRSAPSS, Parameters: der(parameters)}
}

func TestPSS_Parameters(t *testing.T) {
	digest := pkix.AlgorithmIdentifier{Algorithm: OIDDigestAlgorithmSHA256}
	mgfOf := func(id asn1.ObjectIdentifier) pkix.AlgorithmIdentifier {
		data, err := asn1.Marshal(pkix.AlgorithmIdentifier{Algorithm: id})
		if err != nil {
			t.Fatal(err)
		}
		return pkix.AlgorithmIdentifier{Algorithm: oidMGF1, Parameters: asn1.RawValue{FullBytes: data}}
	}

	for name, salt := range map[string]int{"as long as the hash": 32, "the longest of a key": 222, "the longest taken": 2048, "the default": 20} {
		identifier := pssIdentifier(t, func(p *pssParameters) { p.Salt = salt })
		if hash, ok := Algorithms(digest, identifier); hash != crypto.SHA256 || !ok {
			t.Errorf("%s: %v, %t, want it to be checked", name, hash, ok)
		}
	}
	for name, identifier := range map[string]pkix.AlgorithmIdentifier{
		"no parameters":  {Algorithm: OIDEncryptionAlgorithmRSAPSS},
		"all by default": {Algorithm: OIDEncryptionAlgorithmRSAPSS, Parameters: asn1.RawValue{FullBytes: []byte{0x30, 0}}},
		"not a sequence": {Algorithm: OIDEncryptionAlgorithmRSAPSS, Parameters: asn1.NullRawValue},
		"SHA-1": pssIdentifier(t, func(p *pssParameters) {
			p.Hash.Algorithm, p.MGF = OIDDigestAlgorithmSHA1, mgfOf(OIDDigestAlgorithmSHA1)
		}),
		"not the digest": pssIdentifier(t, func(p *pssParameters) {
			p.Hash.Algorithm, p.MGF = OIDDigestAlgorithmSHA384, mgfOf(OIDDigestAlgorithmSHA384)
		}),
		"other MGF hash":   pssIdentifier(t, func(p *pssParameters) { p.MGF = mgfOf(OIDDigestAlgorithmSHA1) }),
		"not MGF1":         pssIdentifier(t, func(p *pssParameters) { p.MGF.Algorithm = OIDDigestAlgorithmSHA256 }),
		"salt too short":   pssIdentifier(t, func(p *pssParameters) { p.Salt = 19 }),
		"salt too long":    pssIdentifier(t, func(p *pssParameters) { p.Salt = 2049 }),
		"negative salt":    pssIdentifier(t, func(p *pssParameters) { p.Salt = -1 }),
		"unknown trailer":  pssIdentifier(t, func(p *pssParameters) { p.Trailer = 2 }),
		"parameters of it": pssIdentifier(t, func(p *pssParameters) { p.Hash.Parameters = asn1.RawValue{FullBytes: []byte{2, 1, 1}} }),
	} {
		if _, ok := Algorithms(digest, identifier); ok {
			t.Errorf("%s: taken", name)
		}
	}
}

func TestPSS_CheckSignature(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signed := []byte("signed attributes")
	h := crypto.SHA256.New()
	h.Write(signed)
	signature, err := rsa.SignPSS(rand.Reader, key, crypto.SHA256, h.Sum(nil), &rsa.PSSOptions{SaltLength: 64})
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{PublicKey: &key.PublicKey, PublicKeyAlgorithm: x509.RSA}
	of := func(salt int) pkix.AlgorithmIdentifier {
		return pssIdentifier(t, func(p *pssParameters) { p.Salt = salt })
	}

	if err := checkSignature(cert, x509.SHA256WithRSAPSS, of(64), signed, signature); err != nil {
		t.Errorf("the salt of the parameters: %v", err)
	}
	if checkSignature(cert, x509.SHA256WithRSAPSS, of(32), signed, signature) == nil {
		t.Error("another salt than in the parameters passes")
	}
	if checkSignature(cert, x509.SHA256WithRSAPSS, of(64), []byte("other attributes"), signature) == nil {
		t.Error("other bytes pass")
	}
	if checkSignature(cert, x509.SHA256WithRSAPSS, of(math.MaxInt), signed, signature) == nil {
		t.Error("a salt longer than any key passes")
	}
	if checkSignature(&x509.Certificate{}, x509.SHA256WithRSAPSS, of(64), signed, signature) == nil {
		t.Error("a certificate without an RSA key passes")
	}
}
