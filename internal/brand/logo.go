package brand

import (
	"bytes"
	"errors"
	"fmt"
	"image"

	"github.com/shurco/firmisto/pkg/pdf/picture"
)

const (
	// MaxLogoBytes is the largest file that a logo may be.
	MaxLogoBytes = 1 << 20
	maxLogoSide  = 2000 // pixels, of the file
	logoHeight   = 400  // pixels, of the stored picture
)

// ErrLogo means that the file cannot be a logo.
var ErrLogo = errors.New("brand: a logo is a PNG or JPEG of at most 1 MB and 2000 x 2000 pixels")

// Picture is a logo as it is stored.
type Picture struct {
	Data          []byte
	MIME          string
	Width, Height int
}

// Logo checks a file from a client and writes it anew, at most 400 pixels high. The new file holds
// only the pixels: nothing else that was in the file of the client, such as a script, is kept.
func Logo(data []byte) (Picture, error) {
	if len(data) > MaxLogoBytes {
		return Picture{}, ErrLogo
	}
	// The header alone tells the size: a small file can hold a picture of gigabytes.
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "png" && format != "jpeg" ||
		config.Width < 1 || config.Height < 1 || config.Width > maxLogoSide || config.Height > maxLogoSide ||
		picture.TooManyScans(data) {
		return Picture{}, ErrLogo
	}
	width, height := config.Width, config.Height
	if height > logoHeight {
		width, height = max(1, (width*logoHeight+height/2)/height), logoHeight
	}
	out, err := picture.Resize(data, format, width, height)
	if err != nil {
		return Picture{}, fmt.Errorf("%w: %w", ErrLogo, err)
	}
	// Written anew it can be larger, and it goes into every email.
	if len(out) > MaxLogoBytes {
		return Picture{}, ErrLogo
	}
	return Picture{Data: out, MIME: "image/" + format, Width: width, Height: height}, nil
}
