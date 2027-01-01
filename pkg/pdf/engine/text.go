package engine

import (
	"slices"
	"strings"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// maxPageChars is how many characters of one page Text reads. A full page of small print has some ten thousand.
const maxPageChars = 100_000

// Char is a character of a page.
type Char struct {
	Rune      rune
	Generated bool // PDFium has added it: a space or a line break that the file does not have
	Box       Box  // its place with the height of its font; empty for one that is not on the page
}

// Text returns the characters of a page in the order in which PDFium reads them, if two braces "{" are among
// them: only such a page can have a tag. Only the characters of lines with a brace have Generated and Box:
// reading the places of all characters of a long document takes too long. skipped tells that the page has the
// braces and too much text to read.
func (d *Doc) Text(page int) (chars []Char, skipped bool, err error) {
	// Loaded anew: after Flatten a page that was loaded does not have the text of its annotations.
	err = d.onLoadedPage(page, func(loaded requests.Page) error {
		chars, skipped, err = d.text(loaded)
		return err
	})
	return chars, skipped, err
}

func (d *Doc) text(page requests.Page) (chars []Char, skipped bool, err error) {
	loaded, err := d.pdfium.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: page})
	if err != nil {
		return nil, false, damaged("read the text of a page", err)
	}
	defer func() {
		_, _ = d.pdfium.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: loaded.TextPage})
	}()

	count, err := d.pdfium.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: loaded.TextPage})
	if err != nil || count.Count <= 0 {
		return nil, false, nil // a page without text
	}
	all, err := d.pdfium.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: loaded.TextPage, Count: count.Count})
	if err != nil || strings.Count(all.Text, "{") < 2 {
		return nil, false, nil // PDFium gives an error for a text without characters
	}
	if count.Count > maxPageChars {
		return nil, true, nil
	}
	chars = make([]Char, count.Count)
	for i := range chars {
		code, err := d.pdfium.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: loaded.TextPage, Index: i})
		if err != nil {
			return nil, false, damaged("read the text of a page", err)
		}
		chars[i] = Char{Rune: rune(code.Unicode)}
	}
	breaks := func(c Char) bool { return c.Rune == '\r' || c.Rune == '\n' }
	for from := 0; from < len(chars); {
		to := from + 1
		for to < len(chars) && !breaks(chars[to]) {
			to++
		}
		braced := slices.ContainsFunc(chars[from:to], func(c Char) bool { return c.Rune == '{' || c.Rune == '}' })
		for i := from; braced && i < to; i++ {
			if err := d.placeChar(page, loaded.TextPage, i, &chars[i]); err != nil {
				return nil, false, damaged("read the text of a page", err)
			}
		}
		from = to
	}
	return chars, false, nil
}

// placeChar reads whether the file has the character and where it stands.
func (d *Doc) placeChar(page requests.Page, text references.FPDF_TEXTPAGE, index int, c *Char) error {
	generated, err := d.pdfium.FPDFText_IsGenerated(&requests.FPDFText_IsGenerated{TextPage: text, Index: index})
	if err != nil {
		return err
	}
	if c.Generated = generated.IsGenerated; c.Generated {
		return nil
	}
	// The loose box has the height of the font, so all characters of a line are equally high.
	found, err := d.pdfium.FPDFText_GetLooseCharBox(&requests.FPDFText_GetLooseCharBox{TextPage: text, Index: index})
	if err != nil {
		return nil //nolint:nilerr // a character without a place
	}
	c.Box, err = d.visibleBox(page, found.Rect)
	return err
}
