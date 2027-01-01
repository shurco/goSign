package mail

import (
	"strings"
	"testing"
)

// An account that only the sign-in provider opens has no Firmisto password, so the notices about
// two-factor authentication cannot speak of that password alone.
func TestNotices_NoPasswordAssumed(t *testing.T) {
	for _, name := range []string{"two_factor_on", "two_factor_off", "two_factor_wrong_codes",
		"recovery_code_used", "recovery_codes_replaced"} {
		if text := builtIn["en"][name].Content; !strings.Contains(text, "sign-in provider") {
			t.Errorf("%s speaks of a Firmisto password only: %s", name, text)
		}
	}
}
