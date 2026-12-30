package pkcs12

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
)

// ErrRSAKeyTooLarge is returned when decoding a file with an RSA private key
// of more than 16384 bits, or with a prime of more than 8192 bits.
var ErrRSAKeyTooLarge = errors.New("pkcs12: RSA private key is too large")

const maxRSABits = 16384

// parsePKCS8PrivateKey refuses large RSA keys before crypto/x509 sees them.
// If the CRT values are missing, crypto/rsa computes a power modulo the prime P,
// before any check, in a time that grows with the cube of its size: 0.3 seconds for
// 8192 bits, 22 seconds for 32768 bits, and hours for what fits in 64 KB.
func parsePKCS8PrivateKey(der []byte) (interface{}, error) {
	// encoding/asn1 allows more fields at the end of a SEQUENCE. Whatever crypto/x509
	// can read as an RSA key can be read here too.
	var outer struct {
		Version    int
		Algorithm  pkix.AlgorithmIdentifier
		PrivateKey []byte
	}
	var key struct{ Version, N, E, D, P, Q *big.Int }
	if _, err := asn1.Unmarshal(der, &outer); err == nil {
		if _, err := asn1.Unmarshal(outer.PrivateKey, &key); err == nil &&
			(key.N.BitLen() > maxRSABits || key.P.BitLen() > maxRSABits/2 || key.Q.BitLen() > maxRSABits/2) {
			return nil, ErrRSAKeyTooLarge
		}
	}
	return x509.ParsePKCS8PrivateKey(fixPKCS8PrivateKey(der))
}
