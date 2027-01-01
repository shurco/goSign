package engine

import (
	"errors"
	"image"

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

// picture draws the only page of d as it is read from its content.
func (d *Doc) picture() (picture *image.RGBA, err error) {
	size, err := d.Size(0)
	if err != nil {
		return nil, err
	}
	err = d.onLoadedPage(0, func(page requests.Page) error {
		picture, err = d.render(page, fitting(size, compareDPI, comparePixels))
		return err
	})
	return picture, err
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
