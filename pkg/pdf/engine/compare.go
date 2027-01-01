package engine

import (
	"errors"
	"image"
	"unicode"

	"github.com/klippa-app/go-pdfium/requests"
)

// The two pictures of a page are compared at this resolution at most, and with these many pixels at most:
// both are in the memory of PDFium at once.
const (
	compareDPI    = 72
	comparePixels = 4_000_000
	compareBlock  = 8  // pixels of a side
	compareSlack  = 12 // levels of 255 by which the mean colour of a block may differ
)

// look is the picture and the text of the only page of d as they are read from its content.
func (d *Doc) look() (picture *image.RGBA, text string, err error) {
	size, err := d.Size(0)
	if err != nil {
		return nil, "", err
	}
	err = d.onLoadedPage(0, func(page requests.Page) error {
		if picture, err = d.render(page, fitting(size, compareDPI, comparePixels)); err != nil {
			return err
		}
		text, err = d.allText(page)
		return err
	})
	return picture, text, err
}

func (d *Doc) allText(page requests.Page) (string, error) {
	loaded, err := d.pdfium.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: page})
	if err != nil {
		return "", damaged("read the text of a page", err)
	}
	defer func() {
		_, _ = d.pdfium.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: loaded.TextPage})
	}()
	count, err := d.pdfium.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: loaded.TextPage})
	if err != nil || count.Count <= 0 {
		return "", nil // a page without text
	}
	all, err := d.pdfium.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: loaded.TextPage, Count: count.Count})
	if err != nil {
		return "", nil // PDFium gives an error for a text without characters
	}
	return all.Text, nil
}

// sameLetters tells if after has every character of before but the removed ones. It catches what a picture
// does not show, such as a lost decimal point. Spaces do not count: PDFium makes them up.
func sameLetters(before, after string, removed []rune) bool {
	left := map[rune]int{}
	count := func(r rune, n int) {
		if !unicode.IsSpace(r) && !unicode.IsControl(r) {
			left[r] += n
		}
	}
	for _, r := range before {
		count(r, 1)
	}
	for _, r := range removed {
		count(r, -1)
	}
	for _, r := range after {
		count(r, -1)
	}
	for _, n := range left {
		if n != 0 {
			return false
		}
	}
	return true
}

func (d *Doc) render(page requests.Page, dpi int) (*image.RGBA, error) {
	drawn, err := d.pdfium.RenderPageInDPI(&requests.RenderPageInDPI{Page: page, DPI: dpi})
	if err != nil {
		return nil, damaged("draw a page", err)
	}
	defer drawn.Cleanup()
	picture, ok := drawn.Result.RenderedImage.(*image.RGBA)
	if !ok {
		return nil, damaged("draw a page", errors.New("there is no picture"))
	}
	// The pixels are in the memory of PDFium, which Cleanup frees.
	kept := *picture
	kept.Pix = append([]byte(nil), picture.Pix...)
	return &kept, nil
}

// looksSame compares the mean colours of small blocks, outside of the masked places. Writing a page anew
// rounds its numbers, which moves the edges of letters by parts of a pixel.
func looksSame(a, b *image.RGBA, masked []Box) bool {
	if a.Rect != b.Rect {
		return false
	}
	w, h := a.Rect.Dx(), a.Rect.Dy()
	skip := make([]bool, w*h)
	for _, box := range masked {
		// One pixel more on every side: the edges of letters bleed over their box.
		for y := max(int(box.Y*float64(h))-1, 0); y < min(int((box.Y+box.H)*float64(h))+2, h); y++ {
			for x := max(int(box.X*float64(w))-1, 0); x < min(int((box.X+box.W)*float64(w))+2, w); x++ {
				skip[y*w+x] = true
			}
		}
	}
	for top := 0; top < h; top += compareBlock {
		for left := 0; left < w; left += compareBlock {
			var difference [3]int
			pixels := 0
			for y := top; y < min(top+compareBlock, h); y++ {
				for x := left; x < min(left+compareBlock, w); x++ {
					if skip[y*w+x] {
						continue
					}
					pixels++
					at := y*a.Stride + 4*x
					for c := range difference {
						difference[c] += int(a.Pix[at+c]) - int(b.Pix[at+c])
					}
				}
			}
			for _, sum := range difference {
				if max(sum, -sum) > compareSlack*pixels {
					return false
				}
			}
		}
	}
	return true
}
