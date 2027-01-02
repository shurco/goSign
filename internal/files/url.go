package files

import (
	"crypto/hmac"
	"encoding/base64"
	"strconv"
	"time"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/secrets"
)

// URL is the address of a picture of a page, variant is KindPreview or KindThumb. An <img> tag sends
// no Authorization header, so the address has a signature. It holds for one to two hours and ends on
// a full hour: the address stays the same for that time, and the cache of the browser works.
func (s *Store) URL(pageID, variant string) string {
	exp := strconv.FormatInt(s.now().Add(2*time.Hour-time.Nanosecond).Truncate(time.Hour).Unix(), 10)
	return "/v1/files/" + pageID + "?variant=" + variant + "&exp=" + exp + "&sig=" + sign(pageID, variant, exp)
}

// archiveLife is how long the address of an archive holds: only long enough for a browser to follow it.
const archiveLife = time.Minute

// ArchiveURL is the address of the archive of an export. A browser follows it without a header and writes the
// file to the disk as it comes. It has no variant: so it is not the address of a picture, and the middlewares
// that read a whole answer leave it alone.
func (s *Store) ArchiveURL(fileID string) string {
	exp := strconv.FormatInt(s.now().Add(archiveLife).Unix(), 10)
	return "/v1/files/" + fileID + "?exp=" + exp + "&sig=" + sign(fileID, "", exp)
}

// Address fills the addresses of the pictures of the pages in documents.
func (s *Store) Address(documents []models.Document) {
	for _, document := range documents {
		for i := range document.PreviewImages {
			picture := &document.PreviewImages[i]
			picture.URL, picture.ThumbURL = s.URL(picture.ID, KindPreview), s.URL(picture.ID, KindThumb)
		}
	}
}

// Signed checks the signature of an address of URL or ArchiveURL, the latter with an empty variant, and tells
// how long the address still holds.
func (s *Store) Signed(pageID, variant, exp, sig string) (left time.Duration, ok bool) {
	until, err := strconv.ParseInt(exp, 10, 64)
	left = time.Unix(until, 0).Sub(s.now())
	return left, err == nil && left > 0 && hmac.Equal([]byte(sig), []byte(sign(pageID, variant, exp)))
}

func sign(pageID, variant, exp string) string {
	return base64.RawURLEncoding.EncodeToString(secrets.MAC("file-url", []byte(pageID+"|"+variant+"|"+exp)))
}
