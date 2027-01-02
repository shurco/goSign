// Package font writes text into PDF files with the embedded Liberation Sans, so that a file looks the same on every
// machine.
package font

import (
	"errors"
	"fmt"

	"github.com/signintech/gopdf"

	"github.com/shurco/firmisto/internal/assets"
)

// Family is the name of the font in a file.
const Family = "Liberation Sans"

// Styles of the font.
const (
	Regular    = ""
	Bold       = "B"
	Italic     = "I"
	BoldItalic = "BI"
)

// Parts of the size of the font.
const (
	LineHeight = 1.15  // from one line to the next
	ascent     = 0.905 // from the base line to the top of the highest letter
)

// frame is drawn for a character that the font does not have.
const frame = '□'

var styles = map[string]struct {
	file  string
	style int
}{
	Regular:    {"LiberationSans-Regular.ttf", gopdf.Regular},
	Bold:       {"LiberationSans-Bold.ttf", gopdf.Bold},
	Italic:     {"LiberationSans-Italic.ttf", gopdf.Italic},
	BoldItalic: {"LiberationSans-BoldItalic.ttf", gopdf.Bold | gopdf.Italic},
}

// Set makes a style the current font of the file. The file gets a style when it is first used: each takes 9 KB, also
// without any text. missing is told each character that the font does not have, maybe more than once; it can be nil.
// Of several functions for one style only the first is used.
func Set(pdf *gopdf.GoPdf, style string, size float64, missing func(rune)) error {
	font, found := styles[style] // gopdf ignores letters of a style that it does not know
	if !found {
		return fmt.Errorf("the font has no style %q", style)
	}
	err := pdf.SetFont(Family, style, size)
	if !errors.Is(err, gopdf.ErrMissingFontFamily) {
		return err
	}
	data, err := assets.Embedded.ReadFile("fonts/" + font.file)
	if err != nil {
		return fmt.Errorf("read the font: %w", err)
	}
	err = pdf.AddTTFFontDataWithOption(Family, data, gopdf.TtfOption{
		Style:                     font.style,
		OnGlyphNotFound:           missing,
		OnGlyphNotFoundSubstitute: func(rune) rune { return frame },
	})
	if err != nil {
		return fmt.Errorf("add %s: %w", font.file, err)
	}
	return pdf.SetFont(Family, style, size)
}

// Write draws a line with the current font, which has this size. Its upper left corner is at x, y.
func Write(pdf *gopdf.GoPdf, x, y, size float64, line string) error {
	pdf.SetXY(x, y+ascent*size)
	return pdf.Text(line)
}
