package docform

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/jpeg" // for image.Decode
	_ "image/png"
	"strings"

	"github.com/shurco/firmisto/pkg/pdf/picture"
)

const (
	maxImage = 1 << 20 // bytes of the file
	// A small file can hold a huge picture, which takes 4 to 8 bytes of memory per pixel.
	maxPixels = 16 << 20
	// All pictures of a signer together. Reading them takes the time of the server.
	maxAllPixels = 4 * maxPixels

	msgImageBroken = "The image cannot be read"
)

// DecodeImage returns the file in the data URL of an image.
func DecodeImage(url string) ([]byte, error) {
	_, data, _ := strings.Cut(url, ";base64,")
	return base64.StdEncoding.DecodeString(data)
}

// checkImage returns what is wrong with the data URL of an image, or "". It takes the pixels of the
// image from the budget.
func checkImage(url string, budget *int64) string {
	kind, _, _ := strings.Cut(url, ";base64,")
	if kind != "data:image/png" && kind != "data:image/jpeg" {
		return "Only PNG and JPEG images are accepted"
	}
	raw, err := DecodeImage(url)
	if err != nil {
		return msgImageBroken
	}
	if len(raw) > maxImage {
		return "The image is larger than 1 MB"
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || "data:image/"+format != kind {
		return msgImageBroken
	}
	pixels := int64(config.Width) * int64(config.Height)
	if pixels > maxPixels {
		return "The image has too many pixels"
	}
	if *budget -= pixels; *budget < 0 {
		return "The images have too many pixels together"
	}
	if picture.TooManyScans(raw) { // before the decoder, which has no limit
		return msgImageBroken
	}
	if _, _, err := image.Decode(bytes.NewReader(raw)); err != nil {
		return msgImageBroken
	}
	return ""
}
