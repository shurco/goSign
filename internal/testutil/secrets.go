package testutil

import (
	"testing"

	"github.com/shurco/firmisto/internal/secrets"
)

// secretKey encrypts the secrets of every test database. It is not used anywhere else.
var secretKey = [secrets.KeySize]byte([]byte("firmisto test: not a real secret"))

// UseSecretKey sets the key of the tests. NewTestDB calls it, so only a test that has set another key needs it.
func UseSecretKey(t *testing.T) {
	t.Helper()

	if err := secrets.SetKey(secretKey); err != nil {
		t.Fatalf("set the secret key: %v", err)
	}
}
