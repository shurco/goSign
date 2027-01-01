package webhooks

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
)

// secretPrefix marks a secret whose key is in base64, as the Standard Webhooks specification writes
// it: https://github.com/standard-webhooks/standard-webhooks/blob/main/spec/standard-webhooks.md
const secretPrefix = "whsec_"

var errSecretForm = errors.New("a secret that starts with " + secretPrefix + " must go on with 24 to 64 bytes in base64")

// NewSecret makes the signing secret of a webhook.
func NewSecret() string {
	key := make([]byte, 32)
	_, _ = rand.Read(key) // never fails
	return secretPrefix + base64.StdEncoding.EncodeToString(key)
}

// CheckSecret refuses a secret that cannot sign. An empty one is not a secret yet.
func CheckSecret(secret string) error {
	if secret == "" {
		return nil
	}
	_, err := secretKey(secret)
	return err
}

// secretKey is the key of the HMAC. A secret without the prefix was chosen by a person or comes from
// an earlier version: its bytes are the key.
func secretKey(secret string) ([]byte, error) {
	encoded, prefixed := strings.CutPrefix(secret, secretPrefix)
	if !prefixed {
		return []byte(secret), nil
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) < 24 || len(key) > 64 {
		return nil, errSecretForm
	}
	return key, nil
}

// sign returns one signature of the header webhook-signature. The header can have several, separated
// by spaces.
func sign(secret, id string, at time.Time, body string) (string, error) {
	key, err := secretKey(secret)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "%s.%d.%s", id, at.Unix(), body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}
