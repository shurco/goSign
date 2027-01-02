package signing

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/mail"
)

// People have agreed to these texts, and their documents keep only the version and the hash. So a text
// does not change: another one is a new version, with a line of its own here.
func TestConsents_NeverChange(t *testing.T) {
	hashes := map[string]string{ // of the texts as JSON
		"draft-1": "ec28ae3d91134da650b4570b62071fc55464f97a83e3ca180efe7859ad4e6222",
		"draft-2": "b6dba19faa2220bf525320d61f6593e1e20e7ee476962457e8e6f000613ca302",
	}
	for _, consent := range consents {
		texts, err := json.Marshal(consent.Texts)
		if got := hexSum(string(texts)); err != nil || got != hashes[consent.Version] {
			t.Errorf("version %q has the hash %s, %v, want %s", consent.Version, got, err, hashes[consent.Version])
		}
	}
}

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
