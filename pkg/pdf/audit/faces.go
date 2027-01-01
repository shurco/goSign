package audit

import (
	"errors"
	"fmt"

	"github.com/signintech/gopdf"

	"github.com/shurco/firmisto/internal/assets"
	"github.com/shurco/firmisto/pkg/pdf/font"
)

// face is a font of the page. The brand fonts have Latin and Cyrillic letters only, so a text with other characters
// is written with the fallback.
type face struct {
	family   string  // also the name of the file in internal/assets/fonts
	fallback string  // style of pkg/pdf/font
	ascent   float64 // parts of the size: from the base line to the top of the highest letter
	line     float64 // and from one line to the next
}

var (
	display = face{family: "SofiaSansExtraCondensed-ExtraBold", fallback: font.Bold, ascent: 1.01, line: 1.2}
	plain   = face{family: "GolosText-Regular", fallback: font.Regular, ascent: 0.98, line: 1.3}
	strong  = face{family: "GolosText-Medium", fallback: font.Bold, ascent: 0.98, line: 1.3}
)

// tone is a color. The paper can be black and white, so no tone says anything that the words do not say.
type tone [3]uint8

var (
	ink      = tone{22, 10, 6}     // --ink of tokens.css
	inkLight = tone{93, 82, 77}    // --ink-2
	inkPale  = tone{197, 194, 193} // a quarter of the ink, between the lines of a table
)

// use makes the face, or its fallback, the current font of the file.
func use(pdf *gopdf.GoPdf, f face, size float64, fallback bool) error {
	if fallback {
		return font.Set(pdf, f.fallback, size, nil)
	}
	err := pdf.SetFont(f.family, "", size)
	if !errors.Is(err, gopdf.ErrMissingFontFamily) {
		return err
	}
	data, err := assets.Embedded.ReadFile("fonts/" + f.family + ".ttf")
	if err != nil {
		return fmt.Errorf("read the font: %w", err)
	}
	if err := pdf.AddTTFFontData(f.family, data); err != nil {
		return fmt.Errorf("add %s: %w", f.family, err)
	}
	return pdf.SetFont(f.family, "", size)
}

// covers tells whether the current font has all characters of the text.
func covers(pdf *gopdf.GoPdf, text string) (bool, error) {
	for _, r := range text {
		if r == '\n' {
			continue
		}
		if found, err := pdf.IsCurrFontContainGlyph(r); err != nil || !found {
			return false, err
		}
	}
	return true, nil
}
