package pdf

import (
	"fmt"

	"github.com/signintech/gopdf"

	"github.com/shurco/gosign/internal/assets"
)

// Names under which the sans fonts are registered in a document.
const (
	sansFont     = "Sans"
	sansBoldFont = "Sans-Bold"
)

// addStandardFonts registers the embedded Liberation Sans, so a document looks the
// same on every machine.
func addStandardFonts(pdf *gopdf.GoPdf) error {
	for _, font := range []struct{ name, file string }{
		{sansFont, "LiberationSans-Regular.ttf"},
		{sansBoldFont, "LiberationSans-Bold.ttf"},
	} {
		data, err := assets.Embedded.ReadFile("fonts/" + font.file)
		if err != nil {
			return fmt.Errorf("read font %s: %w", font.file, err)
		}
		if err := pdf.AddTTFFontData(font.name, data); err != nil {
			return fmt.Errorf("add font %s: %w", font.file, err)
		}
	}
	return nil
}
