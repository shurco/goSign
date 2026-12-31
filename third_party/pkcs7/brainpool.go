package pkcs7

// Certificates with the keys of RFC 5639, which national authorities use and crypto/x509 does not read.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"

	"github.com/ProtonMail/go-crypto/brainpool"
)

// The DER of id-ecPublicKey.
var ecPublicKeyDER = []byte{0x06, 0x07, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x02, 0x01}

// BrainpoolCurve returns the curve of RFC 5639 with this name, or nil for a curve that is not read here.
func BrainpoolCurve(id asn1.ObjectIdentifier) elliptic.Curve {
	switch {
	case id.Equal(asn1.ObjectIdentifier{1, 3, 36, 3, 3, 2, 8, 1, 1, 7}):
		return brainpool.P256r1()
	case id.Equal(asn1.ObjectIdentifier{1, 3, 36, 3, 3, 2, 8, 1, 1, 11}):
		return brainpool.P384r1()
	case id.Equal(asn1.ObjectIdentifier{1, 3, 36, 3, 3, 2, 8, 1, 1, 13}):
		return brainpool.P512r1()
	}
	return nil
}

// ParseCertificate is x509.ParseCertificate that also reads a certificate with such a key. The rest is
// left to crypto/x509: it builds the chains and checks the signatures, crypto/ecdsa with the arithmetic
// of crypto/elliptic for any curve.
func ParseCertificate(der []byte) (*x509.Certificate, error) {
	cert, err := x509.ParseCertificate(der)
	if err == nil {
		return cert, nil
	}
	spki, key, ok := brainpoolKey(der)
	if !ok {
		return nil, err
	}
	// The parser leaves a key of an unknown algorithm aside. So the last byte of the name of the algorithm
	// is changed for the time of the parsing, to 1.2.840.10045.2.127, which nothing is.
	buffer := bytes.Clone(der)
	at := bytes.Index(buffer, spki) + bytes.Index(spki, ecPublicKeyDER) + len(ecPublicKeyDER) - 1
	buffer[at] = 0x7f
	cert, err = x509.ParseCertificate(buffer)
	if err != nil {
		return nil, err
	}
	if cert.PublicKeyAlgorithm != x509.UnknownPublicKeyAlgorithm {
		return nil, errors.New("pkcs7: the certificate has two readings")
	}
	copy(buffer, der) // the Raw fields are parts of the buffer
	cert.PublicKeyAlgorithm, cert.PublicKey = x509.ECDSA, key
	return cert, nil
}

// brainpoolKey returns the SubjectPublicKeyInfo of a certificate and its key, if that is on a curve of
// RFC 5639 and written as an uncompressed point of this curve.
func brainpoolKey(der []byte) ([]byte, *ecdsa.PublicKey, bool) {
	var certificate struct {
		TBS struct {
			Version                                      int `asn1:"optional,explicit,default:0,tag:0"`
			Serial, Signature, Issuer, Validity, Subject asn1.RawValue
			PublicKey                                    struct {
				Raw       asn1.RawContent
				Algorithm pkix.AlgorithmIdentifier
				Point     asn1.BitString
			}
		}
	}
	if _, err := asn1.Unmarshal(der, &certificate); err != nil {
		return nil, nil, false
	}
	spki := certificate.TBS.PublicKey
	var id asn1.ObjectIdentifier
	if _, err := asn1.Unmarshal(spki.Algorithm.Parameters.FullBytes, &id); err != nil || !spki.Algorithm.Algorithm.Equal(OIDPublicKeyAlgorithmEC) {
		return nil, nil, false
	}
	curve := BrainpoolCurve(id)
	if curve == nil {
		return nil, nil, false
	}
	// It takes only an uncompressed point with coordinates below the prime that is on the curve. The
	// replacements in crypto/ecdh and crypto/ecdsa are for the curves of NIST alone.
	x, y := elliptic.Unmarshal(curve, spki.Point.Bytes) //nolint:staticcheck // the only way for another curve
	if x == nil || spki.Point.BitLength != 8*len(spki.Point.Bytes) {
		return nil, nil, false
	}
	return spki.Raw, &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, true //nolint:staticcheck // the same
}

// MaxCertificates is the number of certificates that one message is read with. A verifier builds a chain
// for each of them, and anybody can put as many into a message as he likes.
const MaxCertificates = 64

// parseCertificates is x509.ParseCertificates with ParseCertificate, for MaxCertificates at most.
func parseCertificates(der []byte) ([]*x509.Certificate, error) {
	var certs []*x509.Certificate
	for len(der) > 0 {
		if len(certs) == MaxCertificates {
			return nil, errors.New("pkcs7: too many certificates")
		}
		var one asn1.RawValue
		rest, err := asn1.Unmarshal(der, &one)
		if err != nil {
			return nil, err
		}
		cert, err := ParseCertificate(one.FullBytes)
		if err != nil {
			return nil, err
		}
		certs, der = append(certs, cert), rest
	}
	return certs, nil
}
