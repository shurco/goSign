package testutil

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"sync"
	"time"
)

// Cert is a certificate with its private key.
type Cert struct {
	*x509.Certificate
	Key crypto.Signer
}

// RSAKey is one key for the whole test binary, because making one is slow.
var RSAKey = sync.OnceValue(func() *rsa.PrivateKey { return must(rsa.GenerateKey(rand.Reader, 2048)) })

// ECKey makes a key. P-256 is the fastest curve.
func ECKey(curve elliptic.Curve) *ecdsa.PrivateKey {
	return must(ecdsa.GenerateKey(curve, rand.Reader))
}

// NewCert makes a certificate for signing documents, which is valid for a year. edit changes it before
// it is signed. Without an issuer it signs itself.
func NewCert(name string, key crypto.Signer, issuer *Cert, edit func(*x509.Certificate)) *Cert {
	template := &x509.Certificate{
		SerialNumber:          must(rand.Int(rand.Reader, big.NewInt(1<<62))),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		UnknownExtKeyUsage:    []asn1.ObjectIdentifier{{1, 3, 6, 1, 5, 5, 7, 3, 36}}, // document signing
		BasicConstraintsValid: true,
	}
	if edit != nil {
		edit(template)
	}
	if issuer == nil {
		issuer = &Cert{template, key}
	}
	der := must(x509.CreateCertificate(rand.Reader, template, issuer.Certificate, key.Public(), issuer.Key))
	return &Cert{must(x509.ParseCertificate(der)), key}
}

// NewCA makes a certificate that signs others.
func NewCA(name string, issuer *Cert) *Cert {
	return NewCert(name, ECKey(elliptic.P256()), issuer, func(c *x509.Certificate) {
		c.IsCA, c.KeyUsage, c.UnknownExtKeyUsage = true, x509.KeyUsageCertSign, nil
	})
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
