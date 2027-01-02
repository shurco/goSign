package audit

import (
	"bytes"
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/shurco/firmisto/pkg/pdf/picture"
)

// The largest logo at the top of the page, in points.
const (
	logoWidth  = 150
	logoHeight = 36
)

// writeBrand puts the logo and the name of the organization at the top of the page.
func (s *sheet) writeBrand(b Brand) error {
	x, height := margin, 0.0
	if len(b.Logo) > 0 {
		config, _, err := image.DecodeConfig(bytes.NewReader(b.Logo))
		if err != nil {
			return fmt.Errorf("read the logo: %w", err)
		}
		w, h := fit(float64(config.Width), float64(config.Height), logoWidth, logoHeight)
		if err := picture.Draw(s.GoPdf, b.Logo, x, s.y, w, h, nil); err != nil {
			return err
		}
		x, height = x+w+gap, h
	}
	if b.Name == "" {
		return nil
	}
	r, err := s.lay(headingSize, column{x: x, width: margin + width - x, face: display, tone: ink, text: b.Name})
	if err != nil {
		return err
	}
	top := s.y
	if err := s.write(r); err != nil {
		return err
	}
	s.y = max(s.y, top+height) + gap
	return nil
}

// inkOf is the color of the lines of ink of the signers: the one of the brand, else ink.
func inkOf(b Brand) tone {
	hex, found := strings.CutPrefix(b.Color, "#")
	value, err := strconv.ParseUint(hex, 16, 32)
	if !found || len(hex) != 6 || err != nil {
		return ink
	}
	return tone{uint8(value >> 16), uint8(value >> 8), uint8(value)} //nolint:gosec // the bytes of the color
}
