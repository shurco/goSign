package signing

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/pkg/utils/webutil"
)

//go:embed consent.json
var consentFile []byte

// consents are the texts to which a signer agrees, the current version first. An older version can
// be signed as long as it is in the file, because somebody may have the page open. A text never
// changes under its version. The versions whose name begins with "draft" are not from a lawyer.
var consents = func() []ConsentTexts {
	var versions []ConsentTexts
	if err := json.Unmarshal(consentFile, &versions); err != nil {
		panic(err)
	}
	return versions
}()

var errConsentRequired = webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodeConsentRequired, "Agree to sign the document electronically")

// ConsentTexts is one version of the consent, by language.
type ConsentTexts struct {
	Version string            `json:"version"`
	Texts   map[string]string `json:"texts"`
}

// Consent says which text the signer saw when they agreed.
type Consent struct {
	Version string `json:"version"`
	Locale  string `json:"locale"`
}

// acceptedConsent is what the document keeps of a consent. The hash of the text is in hex.
type acceptedConsent struct {
	Version    string    `json:"version"`
	Locale     string    `json:"locale"`
	TextSHA256 string    `json:"text_sha256"`
	At         time.Time `json:"at"` // UTC
}

// accept gives an error if there is no such text.
func (c Consent) accept(at time.Time) (acceptedConsent, error) {
	i := slices.IndexFunc(consents, func(known ConsentTexts) bool { return known.Version == c.Version })
	if i < 0 {
		return acceptedConsent{}, errConsentRequired
	}
	text, found := consents[i].Texts[c.Locale]
	if !found {
		return acceptedConsent{}, errConsentRequired
	}
	hash := sha256.Sum256([]byte(text))
	return acceptedConsent{
		Version: c.Version, Locale: c.Locale, TextSHA256: hex.EncodeToString(hash[:]), At: at.UTC().Truncate(time.Microsecond),
	}, nil
}
