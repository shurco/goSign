package secrets

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func useKey(t *testing.T, fill byte) {
	t.Helper()

	if err := SetKey([KeySize]byte(bytes.Repeat([]byte{fill}, KeySize))); err != nil {
		t.Fatalf("set key: %v", err)
	}
	t.Cleanup(func() { current.Store(nil) })
}

func encrypt(t *testing.T, plain string) string {
	t.Helper()

	stored, err := Encrypt([]byte(plain))
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	return stored
}

func TestSecrets_RoundTrip(t *testing.T) {
	useKey(t, 1)

	for _, plain := range []string{"", "p", "пароль", "enc:v1:looks encrypted", strings.Repeat("long", 1000)} {
		stored := encrypt(t, plain)
		if !strings.HasPrefix(stored, "enc:v1:") {
			t.Errorf("stored = %.20q, want the prefix enc:v1:", stored)
		}
		if got, err := Decrypt(stored); err != nil || string(got) != plain {
			t.Errorf("decrypted = %.20q, %v, want %.20q", got, err, plain)
		}
		if encrypt(t, plain) == stored {
			t.Error("the same value is stored the same way twice, want a new nonce")
		}
	}
}

func TestSecrets_Tampered(t *testing.T) {
	useKey(t, 1)
	const plain = "hidden-secret"
	stored := encrypt(t, plain)
	sealed, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, "enc:v1:"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	bad := map[string]string{
		"plain":           plain,
		"empty":           "",
		"another version": strings.Replace(stored, "v1", "v2", 1),
		"no data":         "enc:v1:",
		"not base64":      stored + "!",
		"cut":             "enc:v1:" + base64.StdEncoding.EncodeToString(sealed[:len(sealed)-1]),
	}
	for i := range sealed {
		changed := bytes.Clone(sealed)
		changed[i] ^= 1
		bad["changed byte "+string(rune('0'+i))] = "enc:v1:" + base64.StdEncoding.EncodeToString(changed)
	}
	for name, value := range bad {
		if got, err := Decrypt(value); err == nil || got != nil || strings.Contains(err.Error(), plain) {
			t.Errorf("%s: %q, %v, want an error without the value", name, got, err)
		}
	}
	if _, err := Decrypt(plain); !errors.Is(err, ErrNotEncrypted) {
		t.Errorf("plain text: %v, want ErrNotEncrypted", err)
	}

	useKey(t, 2)
	if _, err := Decrypt(stored); err == nil {
		t.Error("another key decrypted the value")
	}
}

func TestMAC(t *testing.T) {
	useKey(t, 1)
	mac := MAC("a", []byte("data"))

	if len(mac) != 32 || !bytes.Equal(mac, MAC("a", []byte("data"))) {
		t.Errorf("MAC = %x, want the same 32 bytes every time", mac)
	}
	for name, other := range map[string][]byte{
		"data": MAC("a", []byte("other")), "purpose": MAC("b", []byte("data")), "border": MAC("ad", []byte("ata")),
	} {
		if bytes.Equal(mac, other) {
			t.Errorf("another %s gives the same MAC", name)
		}
	}
	useKey(t, 2)
	if bytes.Equal(mac, MAC("a", []byte("data"))) {
		t.Error("another key gives the same MAC")
	}
}

// Without a key nothing may be stored as if it were protected.
func TestSecrets_NoKey(t *testing.T) {
	if stored, err := Encrypt([]byte("a")); err == nil {
		t.Errorf("encrypted = %q without a key", stored)
	}
	if _, err := Decrypt("enc:v1:AAAA"); err == nil {
		t.Error("decrypted without a key")
	}
	defer func() {
		if recover() == nil {
			t.Error("MAC without a key does not panic")
		}
	}()
	MAC("a", nil)
}
