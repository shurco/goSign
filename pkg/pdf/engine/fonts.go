package engine

import (
	"strings"
	"unicode"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// signs are the characters besides Latin-1 that the standard fonts of PDFium have. PDFium draws a font that is not in
// the file with one of its own: the 14 standard fonts, whose families begin with "Chrom ", or "Chrome Sans MM" and
// "Chrome Serif MM" for every other name. They have Latin letters only: a Cyrillic letter is an empty place in the
// picture, although its text can be read. The characters were found by drawing U+0021 to U+05FF, U+2000 to U+26FF and
// U+FB00 to U+FB06 with go-pdfium v1.22.0. Courier has a few more, which are left out here.
const signs = "ıŁłŒœŠšŸŽžƒˆˇˉ˘˙˚˛˜˝μ–—‘’‚“”„†‡•…‰‹›⁄€™−∕∙ﬁﬂ"

// lineEndHyphen is what PDFium gives for the hyphen of a word that goes on in the next line.
const lineEndHyphen = '\x02'

func allInStandardFonts(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool {
		return r != lineEndHyphen && !unicode.IsSpace(r) && (r < ' ' || r > unicode.MaxLatin1) && !strings.ContainsRune(signs, r)
	})
}

// looseFonts tells if a page has text that the picture may show with other letters, or not at all.
func (d *Doc) looseFonts() (bool, error) {
	left := maxObjects
	for page := range d.pages {
		if left == 0 {
			break
		}
		count, err := d.pdfium.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: d.page(page)})
		if err != nil {
			return false, err
		}
		text, err := d.pdfium.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: d.page(page)})
		if err != nil {
			return false, err
		}
		chars, err := d.pdfium.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: text.TextPage})
		if err != nil {
			return false, err
		}
		all, err := d.pdfium.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: text.TextPage, Count: chars.Count})
		if err != nil {
			return false, err
		}
		search := fontSearch{Doc: d, text: text.TextPage, left: &left, latin: allInStandardFonts(all.Text)}
		loose, err := search.objects(count.Count, func(i int) (references.FPDF_PAGEOBJECT, error) {
			object, err := d.pdfium.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: d.page(page), Index: i})
			if err != nil {
				return "", err
			}
			return object.PageObject, nil
		})
		if err != nil || loose {
			return loose, err
		}
		if _, err := d.pdfium.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: text.TextPage}); err != nil {
			return false, err
		}
	}
	return false, nil
}

// fontSearch looks for a loose font on one page.
type fontSearch struct {
	*Doc
	text references.FPDF_TEXTPAGE
	left *int // objects that may still be looked at

	latin bool // the standard fonts have all characters of the page
}

func (s fontSearch) objects(count int, get func(int) (references.FPDF_PAGEOBJECT, error)) (bool, error) {
	for i := range count {
		if *s.left == 0 {
			return false, nil
		}
		*s.left--
		object, err := get(i)
		if err != nil {
			return false, err
		}
		if loose, err := s.object(object); err != nil || loose {
			return loose, err
		}
	}
	return false, nil
}

func (s fontSearch) object(object references.FPDF_PAGEOBJECT) (bool, error) {
	kind, err := s.pdfium.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: object})
	if err != nil {
		return false, err
	}
	switch kind.Type {
	case enums.FPDF_PAGEOBJ_TEXT:
		return s.looseText(object)
	case enums.FPDF_PAGEOBJ_FORM:
		count, err := s.pdfium.FPDFFormObj_CountObjects(&requests.FPDFFormObj_CountObjects{PageObject: object})
		if err != nil {
			return false, err
		}
		return s.objects(count.Count, func(i int) (references.FPDF_PAGEOBJECT, error) {
			inner, err := s.pdfium.FPDFFormObj_GetObject(&requests.FPDFFormObj_GetObject{PageObject: object, Index: uint64(i)})
			if err != nil {
				return "", err
			}
			return inner.PageObject, nil
		})
	}
	return false, nil
}

func (s fontSearch) looseText(object references.FPDF_PAGEOBJECT) (bool, error) {
	mode, err := s.pdfium.FPDFTextObj_GetTextRenderMode(&requests.FPDFTextObj_GetTextRenderMode{PageObject: object})
	if err != nil {
		return false, err
	}
	if mode.TextRenderMode == enums.FPDF_TEXTRENDERMODE_INVISIBLE { // the text layer of a scan
		return false, nil
	}

	font, err := s.pdfium.FPDFTextObj_GetFont(&requests.FPDFTextObj_GetFont{PageObject: object})
	if err != nil {
		return false, err
	}
	embedded, err := s.pdfium.FPDFFont_GetIsEmbedded(&requests.FPDFFont_GetIsEmbedded{Font: font.Font})
	if err != nil || embedded.IsEmbedded {
		return false, err
	}
	family, err := s.pdfium.FPDFFont_GetFamilyName(&requests.FPDFFont_GetFamilyName{Font: font.Font})
	if err != nil {
		return false, err
	}
	switch {
	case strings.HasPrefix(family.FamilyName, "Chrom Symbol"), strings.HasPrefix(family.FamilyName, "Chrom Dingbats"):
		return false, nil // signs of their own instead of letters
	case !strings.HasPrefix(family.FamilyName, "Chrom "):
		return true, nil
	case s.latin: // the text of one object is slow to get on a page with many
		return false, nil
	}
	text, err := s.pdfium.FPDFTextObj_GetText(&requests.FPDFTextObj_GetText{PageObject: object, TextPage: s.text})
	if err != nil {
		return false, nil //nolint:nilerr // PDFium gives an error for a text without characters
	}
	return !allInStandardFonts(text.Text), nil
}
