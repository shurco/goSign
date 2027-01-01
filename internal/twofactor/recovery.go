package twofactor

import (
	"crypto/rand"
	"strings"
)

const (
	recoveryCodes  = 10 // codes of one set
	recoveryLength = 10 // characters of a code without its dash: 50 bits
)

// NewRecoveryCodes makes a set of codes, each good for one sign-in, written as "abcde-fghij".
func NewRecoveryCodes() []string {
	codes := make([]string, recoveryCodes)
	for i := range codes {
		text := strings.ToLower(rand.Text()[:recoveryLength])
		codes[i] = text[:recoveryLength/2] + "-" + text[recoveryLength/2:]
	}
	return codes
}

// Normalize returns a recovery code as it is compared: a person may type it in upper case, without
// the dash or with spaces.
func Normalize(code string) string {
	return strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(code))
}

// IsAppCode tells a code of the app, six digits, from a recovery code.
func IsAppCode(code string) bool {
	return len(code) == int(options.Digits) && strings.Trim(code, "0123456789") == ""
}
