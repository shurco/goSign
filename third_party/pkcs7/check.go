package pkcs7

import (
	"crypto"
	"crypto/rsa"
	"crypto/x509"
)

// bareDigestInfo is the DigestInfo of a hash without the NULL parameters of its algorithm, up to the hash
// itself. RFC 4055 2.1 asks to accept both forms, crypto/rsa accepts only the one with NULL.
var bareDigestInfo = map[x509.SignatureAlgorithm]struct {
	hash   crypto.Hash
	prefix string
}{
	x509.SHA256WithRSA: {crypto.SHA256, "\x30\x2f\x30\x0b\x06\x09\x60\x86\x48\x01\x65\x03\x04\x02\x01\x04\x20"},
	x509.SHA384WithRSA: {crypto.SHA384, "\x30\x3f\x30\x0b\x06\x09\x60\x86\x48\x01\x65\x03\x04\x02\x02\x04\x30"},
	x509.SHA512WithRSA: {crypto.SHA512, "\x30\x4f\x30\x0b\x06\x09\x60\x86\x48\x01\x65\x03\x04\x02\x03\x04\x40"},
}

// checkSignature is x509.Certificate.CheckSignature, which takes an RSA signature without the NULL too.
func checkSignature(cert *x509.Certificate, algorithm x509.SignatureAlgorithm, signed, signature []byte) error {
	err := cert.CheckSignature(algorithm, signed, signature)
	bare, known := bareDigestInfo[algorithm]
	key, isRSA := cert.PublicKey.(*rsa.PublicKey)
	if err == nil || !known || !isRSA {
		return err
	}
	hash := bare.hash.New()
	hash.Write(signed)
	// Without a hash algorithm the whole padded block is compared with these bytes.
	if rsa.VerifyPKCS1v15(key, 0, hash.Sum([]byte(bare.prefix)), signature) != nil {
		return err
	}
	return nil
}
