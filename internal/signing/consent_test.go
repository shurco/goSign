package signing

import (
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/mail"
)

// The page of the signer has the languages of the emails.
func TestConsents(t *testing.T) {
	seen := map[string]bool{}
	for _, consent := range consents {
		if consent.Version == "" || seen[consent.Version] {
			t.Errorf("version %q is empty or comes twice", consent.Version)
		}
		seen[consent.Version] = true
		for _, locale := range mail.Locales {
			if text := consent.Texts[locale]; text == "" || text != strings.TrimSpace(text) {
				t.Errorf("text %q of %s = %q", locale, consent.Version, text)
			}
		}
	}
}
