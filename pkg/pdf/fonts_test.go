package pdf

import (
	"testing"

	"github.com/signintech/gopdf"
)

func TestStandardFonts_SetNormalSetBold_fallback(t *testing.T) {
	var p gopdf.GoPdf
	p.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	// No TTF registered: exercise helvetica fallback branches.
	f := standardFonts{NormalName: "Sans", BoldName: "Sans-Bold"}
	f.SetNormal(&p, 10)
	f.SetBold(&p, 12)
}

func TestStandardFonts_SetNormalSetBold_withTTF(t *testing.T) {
	var p gopdf.GoPdf
	p.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	fs := addStandardFonts(&p, "")
	if !fs.NormalOK {
		t.Skip("no TTF on this system")
	}
	fs.SetNormal(&p, 10)
	fs.SetBold(&p, 11)
}

// Minimal server images have no system fonts, so the embedded ones must always work.
func TestAddFont_fallsBackToEmbedded(t *testing.T) {
	var p gopdf.GoPdf
	p.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	for name, file := range map[string]string{"Sans": "LiberationSans-Regular.ttf", "Sans-Bold": "LiberationSans-Bold.ttf"} {
		if !addFont(&p, name, file) {
			t.Fatalf("embedded %s was not registered", file)
		}
		if err := p.SetFont(name, "", 10); err != nil {
			t.Fatalf("SetFont(%s): %v", name, err)
		}
	}
}
