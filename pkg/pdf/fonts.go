package pdf

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/signintech/gopdf"

	"github.com/shurco/gosign/internal/assets"
)

type standardFonts struct {
	NormalName string
	BoldName   string
	NormalOK   bool
	BoldOK     bool
}

// addStandardFonts registers a normal and a bold sans font: from assetsDir (if provided),
// then from the system, then from the embedded assets.
//
// This is used by non-certificate PDF generation code and tests to avoid relying
// on gopdf "core fonts" which can panic in some environments.
func addStandardFonts(pdf *gopdf.GoPdf, assetsDir string) standardFonts {
	const normalName = "Sans"
	const boldName = "Sans-Bold"
	const normalFile = "LiberationSans-Regular.ttf"
	const boldFile = "LiberationSans-Bold.ttf"

	normalCandidates := []string{
		"/usr/share/fonts/truetype/liberation/" + normalFile,
		"/usr/share/fonts/truetype/liberation2/" + normalFile,
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	}
	boldCandidates := []string{
		"/usr/share/fonts/truetype/liberation/" + boldFile,
		"/usr/share/fonts/truetype/liberation2/" + boldFile,
		"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
	}
	if ad := strings.TrimSpace(assetsDir); ad != "" {
		normalCandidates = slices.Insert(normalCandidates, 0, filepath.Join(ad, "fonts", normalFile))
		boldCandidates = slices.Insert(boldCandidates, 0, filepath.Join(ad, "fonts", boldFile))
	}

	return standardFonts{
		NormalName: normalName,
		BoldName:   boldName,
		NormalOK:   addFont(pdf, normalName, normalFile, normalCandidates...),
		BoldOK:     addFont(pdf, boldName, boldFile, boldCandidates...),
	}
}

// addFont registers name from the first readable path, else from the embedded font file.
func addFont(pdf *gopdf.GoPdf, name, embeddedFile string, paths ...string) bool {
	for _, p := range paths {
		if err := pdf.AddTTFFont(name, p); err == nil {
			return true
		}
	}
	data, err := assets.Embedded.ReadFile("fonts/" + embeddedFile)
	return err == nil && pdf.AddTTFFontData(name, data) == nil
}

// SetNormal applies the registered normal TTF or falls back to core Helvetica.
func (f standardFonts) SetNormal(pdf *gopdf.GoPdf, size int) {
	if f.NormalOK {
		_ = pdf.SetFont(f.NormalName, "", size)
		return
	}
	_ = pdf.SetFont("helvetica", "", size)
}

// SetBold applies the registered bold TTF or falls back to Helvetica bold style.
func (f standardFonts) SetBold(pdf *gopdf.GoPdf, size int) {
	if f.BoldOK {
		_ = pdf.SetFont(f.BoldName, "", size)
		return
	}
	_ = pdf.SetFont("helvetica", "B", size)
}
