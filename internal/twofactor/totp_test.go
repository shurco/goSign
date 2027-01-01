package twofactor

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

const secret = "JBSWY3DPEHPK3PXP"

// The code of the neighbouring step is taken, the one after it is not.
func TestTOTP_ClockSkew(t *testing.T) {
	now := time.Unix(1_800_000_015, 0) // in the middle of a step
	step := now.Unix() / period

	for name, tt := range map[string]struct {
		offset int64
		ok     bool
	}{
		"now": {0, true}, "a step behind": {-1, true}, "a step ahead": {1, true},
		"two steps behind": {-2, false}, "two steps ahead": {2, false},
	} {
		code, err := totp.GenerateCodeCustom(secret, time.Unix((step+tt.offset)*period, 0), options)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := Step(secret, code, now)
		if ok != tt.ok || ok && got != step+tt.offset {
			t.Errorf("%s: step = %d, %t, want %d, %t", name, got, ok, step+tt.offset, tt.ok)
		}
	}
}

func TestStep_NoCode(t *testing.T) {
	for _, code := range []string{"", "abcdef", "1234567"} {
		if _, ok := Step(secret, code, time.Now()); ok {
			t.Errorf("%q was taken", code)
		}
	}
}
