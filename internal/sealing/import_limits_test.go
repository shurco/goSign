package sealing

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"slices"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

var (
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidEncryptedData = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 6}
	oidShroudedKey   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 2}
	oidPBES2         = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 13}
	oidPBKDF2        = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 12}
	oidHMACSHA256    = asn1.ObjectIdentifier{1, 2, 840, 113549, 2, 9}
	oidAES256CBC     = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 1, 42}
	oidRSA           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
)

// tagged is a value of PKCS#12 with its type: a part of the file or a bag.
type tagged struct {
	Type  asn1.ObjectIdentifier
	Value asn1.RawValue
}

func der(t *testing.T, value any) []byte {
	t.Helper()

	encoded, err := asn1.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func tag(kind asn1.ObjectIdentifier, value []byte) tagged {
	return tagged{kind, asn1.RawValue{Class: asn1.ClassContextSpecific, IsCompound: true, Bytes: value}}
}

func algorithm(t *testing.T, kind asn1.ObjectIdentifier, parameters any) pkix.AlgorithmIdentifier {
	t.Helper()
	return pkix.AlgorithmIdentifier{Algorithm: kind, Parameters: asn1.RawValue{FullBytes: der(t, parameters)}}
}

// encrypt encrypts with an empty password and one round, and tells the reader to take rounds.
func encrypt(t *testing.T, plain []byte, rounds int) (pkix.AlgorithmIdentifier, []byte) {
	t.Helper()

	salt, iv := make([]byte, 8), make([]byte, aes.BlockSize)
	key, err := pbkdf2.Key(sha256.New, "", salt, 1, 32)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	padding := aes.BlockSize - len(plain)%aes.BlockSize
	encrypted := append(bytes.Clone(plain), bytes.Repeat([]byte{byte(padding)}, padding)...)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(encrypted, encrypted)

	return algorithm(t, oidPBES2, struct{ Derivation, Encryption pkix.AlgorithmIdentifier }{
		algorithm(t, oidPBKDF2, struct {
			Salt   []byte
			Rounds int
			Hash   pkix.AlgorithmIdentifier
		}{salt, rounds, algorithm(t, oidHMACSHA256, asn1.NullRawValue)}),
		algorithm(t, oidAES256CBC, iv),
	}), encrypted
}

// nestedKeyFile is a file with an empty password. The key is encrypted twice, so nobody sees the
// rounds that it asks for before the outer part is decrypted.
func nestedKeyFile(t *testing.T, key []byte, rounds int) []byte {
	t.Helper()

	inner, encryptedKey := encrypt(t, key, rounds)
	bag := tag(oidShroudedKey, der(t, struct {
		Algorithm pkix.AlgorithmIdentifier
		Data      []byte
	}{inner, encryptedKey}))

	type content struct {
		Type      asn1.ObjectIdentifier
		Algorithm pkix.AlgorithmIdentifier
		Data      []byte `asn1:"tag:0"`
	}
	outer, encryptedBags := encrypt(t, der(t, []tagged{bag}), 1)
	part := tag(oidEncryptedData, der(t, struct {
		Version int
		Content content
	}{0, content{oidData, outer, encryptedBags}}))

	return der(t, struct {
		Version int
		Parts   tagged
	}{3, tag(oidData, der(t, der(t, []tagged{part})))})
}

func TestReadKeyFile_Limits(t *testing.T) {
	largePrime := new(big.Int).SetBit(big.NewInt(1), 8192, 1)
	largeKey := der(t, struct {
		Version   int
		Algorithm pkix.AlgorithmIdentifier
		Key       []byte
	}{0, algorithm(t, oidRSA, asn1.NullRawValue), der(t, struct{ Version, N, E, D, P, Q *big.Int }{
		new(big.Int), big.NewInt(35), big.NewInt(5), big.NewInt(5), largePrime, big.NewInt(7),
	})})

	for _, tt := range []struct {
		name string
		file []byte
		want error
	}{
		{"too many rounds", nestedKeyFile(t, nil, 10_000_001), errKeyRounds},
		{"too large a prime", nestedKeyFile(t, largeKey, 1), errKeyWeak},
	} {
		if _, err := readKeyFile(t.Context(), tt.file, ""); err != tt.want {
			t.Errorf("%s: read = %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestReadKeyFile_Certificates(t *testing.T) {
	cert := testutil.NewCert("Acme", testutil.RSAKey(), nil, nil)
	for count, want := range map[int]error{maxFileCerts: nil, maxFileCerts + 1: errKeyCerts} {
		others := slices.Repeat([]*testutil.Cert{cert}, count-1)
		if _, err := readKeyFile(t.Context(), p12File(t, modern, cert.Key, cert, others...), filePassword); err != want {
			t.Errorf("%d certificates: read = %v, want %v", count, err, want)
		}
	}
}
