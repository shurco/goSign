package pkcs7

// RSASSA-PSS (RFC 4055 3.1, RFC 4056). crypto/x509 checks it only with a salt as long as the hash, and
// signing programs write other lengths too, so the parameters are read here.

import (
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
)

// OIDEncryptionAlgorithmRSAPSS is id-RSASSA-PSS.
var OIDEncryptionAlgorithmRSAPSS = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 10}

var oidMGF1 = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 8}

// minSalt is the salt of RFC 8017 without parameters, which fits SHA-1. Nobody writes a shorter one.
const minSalt = 20

// maxSalt is more than a key of 16384 bits has room for. crypto/rsa panics with a salt near the largest
// int.
const maxSalt = 2048

// Without a hash and a mask function the parameters mean SHA-1, which is not taken.
type pssParameters struct {
	Hash    pkix.AlgorithmIdentifier `asn1:"optional,explicit,tag:0"`
	MGF     pkix.AlgorithmIdentifier `asn1:"optional,explicit,tag:1"`
	Salt    int                      `asn1:"optional,explicit,tag:2,default:20"`
	Trailer int                      `asn1:"optional,explicit,tag:3,default:1"`
}

// readPSS returns the hash of the parameters, with the algorithm of crypto/x509 and the salt that
// belong to them. It takes SHA-256, SHA-384 and SHA-512, the same one for the mask.
func readPSS(parameters asn1.RawValue) (crypto.Hash, x509.SignatureAlgorithm, int, error) {
	fail := func() (crypto.Hash, x509.SignatureAlgorithm, int, error) {
		return 0, -1, 0, errors.New("pkcs7: unsupported RSASSA-PSS parameters")
	}
	var p pssParameters
	var mask pkix.AlgorithmIdentifier
	if rest, err := asn1.Unmarshal(parameters.FullBytes, &p); err != nil || len(rest) > 0 || p.Salt < minSalt || p.Salt > maxSalt || p.Trailer != 1 {
		return fail()
	}
	if _, err := asn1.Unmarshal(p.MGF.Parameters.FullBytes, &mask); err != nil || !p.MGF.Algorithm.Equal(oidMGF1) ||
		!mask.Algorithm.Equal(p.Hash.Algorithm) || !algorithmIdentifierParametersAbsentOrNull(p.Hash.Parameters) {
		return fail()
	}
	switch {
	case p.Hash.Algorithm.Equal(OIDDigestAlgorithmSHA256):
		return crypto.SHA256, x509.SHA256WithRSAPSS, p.Salt, nil
	case p.Hash.Algorithm.Equal(OIDDigestAlgorithmSHA384):
		return crypto.SHA384, x509.SHA384WithRSAPSS, p.Salt, nil
	case p.Hash.Algorithm.Equal(OIDDigestAlgorithmSHA512):
		return crypto.SHA512, x509.SHA512WithRSAPSS, p.Salt, nil
	}
	return fail()
}

// checkPSS checks a signature with the salt that its parameters tell.
func checkPSS(cert *x509.Certificate, parameters asn1.RawValue, signed, signature []byte) error {
	hash, _, salt, err := readPSS(parameters)
	if err != nil {
		return err
	}
	key, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return errors.New("pkcs7: RSASSA-PSS without an RSA key")
	}
	digest := hash.New()
	digest.Write(signed)
	return rsa.VerifyPSS(key, hash, digest.Sum(nil), signature, &rsa.PSSOptions{SaltLength: salt})
}
