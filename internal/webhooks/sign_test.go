package webhooks

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

// The vector is TestWebhookSign of the Go library of the specification:
// https://github.com/standard-webhooks/standard-webhooks/blob/main/libraries/go/webhook_test.go
func TestDeliver_SignatureVector(t *testing.T) {
	const want = "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE="
	got, err := sign("whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw", "msg_p5jXN8AQM9LWM0D4loKWxJek",
		time.Unix(1614265330, 0), `{"test": 2432232314}`)
	if err != nil || got != want {
		t.Errorf("signature = %q, %v, want %q", got, err, want)
	}
}

// A secret of an earlier version has no prefix: its bytes are the key, so the receiver can use the
// same secret as whsec_ and base64.
func TestSign_SecretWithoutPrefix(t *testing.T) {
	const old = "an old secret of any length"
	at := time.Unix(1614265330, 0)
	plain, err := sign(old, "id", at, "{}")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := sign("whsec_"+base64.StdEncoding.EncodeToString([]byte(old)), "id", at, "{}")
	if err != nil || encoded != plain {
		t.Errorf("signature with the encoded secret = %q, %v, want %q", encoded, err, plain)
	}
}

func TestSecret(t *testing.T) {
	made := NewSecret()
	key, err := secretKey(made)
	if err != nil || !strings.HasPrefix(made, "whsec_") || len(key) != 32 || made == NewSecret() {
		t.Errorf("NewSecret() = a key of %d bytes, %v, want a new one of 32", len(key), err)
	}

	for secret, ok := range map[string]bool{
		"":             true, // the server makes one, or keeps the stored one
		"chosen words": true,
		made:           true,
		"whsec_":       false,
		"whsec_!!!":    false,
		"whsec_" + base64.StdEncoding.EncodeToString(make([]byte, 23)): false,
		"whsec_" + base64.StdEncoding.EncodeToString(make([]byte, 24)): true,
		"whsec_" + base64.StdEncoding.EncodeToString(make([]byte, 64)): true,
		"whsec_" + base64.StdEncoding.EncodeToString(make([]byte, 65)): false,
	} {
		if err := CheckSecret(secret); (err == nil) != ok {
			t.Errorf("CheckSecret(%q) = %v, want ok = %t", secret, err, ok)
		}
	}
}
