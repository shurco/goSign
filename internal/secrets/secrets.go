// Package secrets encrypts what must not lie open in the database: passwords, API keys and other
// secrets that Firmisto has to send to somebody. The key comes from FIRMISTO_SECRET_KEY.
//
// Only internal/queries encrypts and decrypts, so the rest of the code sees plain values.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"sync/atomic"
)

// KeySize is the length of the key in bytes.
const KeySize = 32

// prefix has the version of the format, so that another key or algorithm can be added later.
const prefix = "enc:v1:"

// ErrNotEncrypted means that the value was stored as plain text.
var ErrNotEncrypted = errors.New("the value is not encrypted")

var (
	errNoKey      = errors.New("secrets: the key is not set")
	errUnreadable = errors.New("the value was changed or encrypted with another key")
)

// keys are derived from the key of the server, one for every use of it.
type keys struct {
	aead cipher.AEAD
	root []byte // the pseudorandom key of HKDF, for the keys of MAC
}

var current atomic.Pointer[keys]

// SetKey sets the key of the server. It comes before every other function of the package.
func SetKey(key [KeySize]byte) error {
	root, err := hkdf.Extract(sha256.New, key[:], nil)
	if err != nil {
		return err
	}
	encryptionKey, err := hkdf.Expand(sha256.New, root, "firmisto encryption", KeySize)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(encryptionKey)
	if err != nil {
		return err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return err
	}
	current.Store(&keys{aead: aead, root: root})
	return nil
}

// Encrypt returns "enc:v1:" and the base64 of the nonce and the AES-256-GCM ciphertext.
func Encrypt(plain []byte) (string, error) {
	k := current.Load()
	if k == nil {
		return "", errNoKey
	}
	return prefix + base64.StdEncoding.EncodeToString(k.aead.Seal(nil, nil, plain, nil)), nil
}

// Decrypt opens a value of Encrypt. The error never has the value in it.
func Decrypt(stored string) ([]byte, error) {
	k := current.Load()
	if k == nil {
		return nil, errNoKey
	}
	encoded, ok := strings.CutPrefix(stored, prefix)
	if !ok {
		return nil, ErrNotEncrypted
	}
	sealed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errUnreadable
	}
	plain, err := k.aead.Open(nil, nil, sealed, nil)
	if err != nil {
		return nil, errUnreadable
	}
	return plain, nil
}

// MAC returns the HMAC-SHA256 of the data. Every purpose has its own key, so a MAC made for one
// purpose is worth nothing for another. It panics if the key is not set.
func MAC(purpose string, data []byte) []byte {
	k := current.Load()
	if k == nil {
		panic(errNoKey)
	}
	key, err := hkdf.Expand(sha256.New, k.root, "firmisto mac "+purpose, KeySize)
	if err != nil {
		panic(err) // only for a length that HKDF cannot give
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}
