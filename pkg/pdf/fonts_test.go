package pdf

import (
	"testing"

	"github.com/signintech/gopdf"
)

// The fonts come from the binary, so documents look the same on every machine.
func TestAddStandardFonts(t *testing.T) {
	var p gopdf.GoPdf
	p.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	if err := addStandardFonts(&p); err != nil {
		t.Fatalf("addStandardFonts: %v", err)
	}
	for _, name := range []string{sansFont, sansBoldFont} {
		if err := p.SetFont(name, "", 10); err != nil {
			t.Errorf("SetFont(%s): %v", name, err)
		}
	}
}
