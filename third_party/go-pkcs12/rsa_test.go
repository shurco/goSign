package pkcs12

import (
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
	"testing"
)

// rsaKeyOf is a PKCS#8 RSA key without the CRT values. The numbers fit together only in their size.
func rsaKeyOf(t *testing.T, nBits, pBits, qBits int) []byte {
	number := func(bits int) *big.Int { return new(big.Int).SetBit(big.NewInt(1), bits-1, 1) }
	type pkcs8 struct {
		Version    int
		Algorithm  pkix.AlgorithmIdentifier
		PrivateKey []byte
	}
	return mustMarshal(t, pkcs8{
		Algorithm: pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}, Parameters: asn1.NullRawValue},
		PrivateKey: mustMarshal(t, struct{ Version, N, E, D, P, Q *big.Int }{
			new(big.Int), number(nBits), big.NewInt(65537), big.NewInt(3), number(pBits), number(qBits),
		}),
	})
}

func TestDecodeLargeRSAKey(t *testing.T) {
	password, err := bmpStringZeroTerminated(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name                string
		nBits, pBits, qBits int
		tooLarge            bool
	}{
		{"modulus", maxRSABits + 1, 1024, 1024, true},
		{"P", 2048, maxRSABits/2 + 1, 1024, true},
		{"Q", 2048, 1024, maxRSABits/2 + 1, true},
		{"none", 2048, 1024, 1024, false}, // still an error, because N is not P*Q
	} {
		der := rsaKeyOf(t, test.nBits, test.pBits, test.qBits)

		info := encryptedPrivateKeyInfo{AlgorithmIdentifier: pbes2Algorithm(t, 1)}
		if err := pbEncrypt(&info, der, password); err != nil {
			t.Fatal(err)
		}
		shrouded := safeBag{Id: oidPKCS8ShroundedKeyBag, Value: explicit(mustMarshal(t, info))}
		plain := safeBag{Id: oidKeyBag, Value: explicit(der)}

		for name, bag := range map[string]safeBag{"shrouded key bag": shrouded, "key bag": plain} {
			_, _, _, err := DecodeChain(testFile(t, nil, safeWith(t, oidPBES2, bag)), testPassword)
			if err == nil || errors.Is(err, ErrRSAKeyTooLarge) != test.tooLarge {
				t.Errorf("%s, large %s: got error %v", name, test.name, err)
			}
		}
	}
}
