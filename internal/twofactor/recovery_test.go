package twofactor

import (
	"regexp"
	"testing"
)

func TestNewRecoveryCodes(t *testing.T) {
	codes := NewRecoveryCodes()
	form := regexp.MustCompile(`^[a-z2-7]{5}-[a-z2-7]{5}$`)
	seen := map[string]bool{}
	for _, code := range codes {
		if !form.MatchString(code) || IsAppCode(Normalize(code)) {
			t.Errorf("code %q", code)
		}
		seen[code] = true
	}
	if len(seen) != 10 {
		t.Errorf("%d different codes, want 10", len(seen))
	}
}

func TestNormalize(t *testing.T) {
	for _, typed := range []string{"abcde-fghij", "ABCDE-FGHIJ", "abcdefghij", " abcde fghij "} {
		if got := Normalize(typed); got != "abcdefghij" {
			t.Errorf("Normalize(%q) = %q", typed, got)
		}
	}
}

func TestIsAppCode(t *testing.T) {
	for code, want := range map[string]bool{"000000": true, "123456": true, "12345": false, "1234567": false, "abcdef": false, "abcdefghij": false} {
		if IsAppCode(code) != want {
			t.Errorf("IsAppCode(%q) = %t", code, !want)
		}
	}
}
