// Package picture draws PNG and JPEG pictures into PDF files.
package picture

import (
	"bytes"
	"fmt"
	"image"
	"math"

	"github.com/signintech/gopdf"
)

// maxDPI is enough for a signature on paper. An upload has up to 16 million pixels, and PDFium copies a picture into
// every page where it stands: without a limit the finished file could be too large to be finished.
const maxDPI = 150

// Draw puts a picture in the middle of a rectangle, as large as its proportions allow.
//
// ponytail: a large picture is made smaller again for each of its places. If a document with one on hundreds of pages
// takes too long, keep the result by the hash of the picture and the size.
func Draw(pdf *gopdf.GoPdf, data []byte, x, y, w, h float64) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("read the picture: %w", err)
	}
	scale := min(w/float64(config.Width), h/float64(config.Height))
	size := gopdf.Rect{W: float64(config.Width) * scale, H: float64(config.Height) * scale}
	x += (w - size.W) / 2
	y += (h - size.H) / 2

	width, height := min(config.Width, pixels(size.W)), min(config.Height, pixels(size.H))
	if width*height < config.Width*config.Height {
		small, err := resize(data, format, width, height)
		if err != nil {
			return fmt.Errorf("make the picture smaller: %w", err)
		}
		if len(small) < len(data) { // a drawing in few colors can grow
			data = small
		}
	}
	if drawBytes(pdf, data, x, y, size) == nil {
		return nil
	}
	// gopdf reads fewer kinds than a browser, for example no PNG with 16 bits or with interlacing.
	plain, err := resize(data, "png", width, height)
	if err != nil {
		return fmt.Errorf("convert the picture: %w", err)
	}
	if err := drawBytes(pdf, plain, x, y, size); err != nil {
		return fmt.Errorf("draw the picture: %w", err)
	}
	return nil
}

// pixels is how many a side of this length in points needs.
func pixels(side float64) int { return max(1, int(math.Ceil(side*maxDPI/72))) }

func drawBytes(pdf *gopdf.GoPdf, data []byte, x, y float64, size gopdf.Rect) error {
	holder, err := gopdf.ImageHolderByBytes(data) // its id is a hash: the same picture gets into the file once
	if err != nil {
		return err
	}
	return pdf.ImageByHolder(holder, x, y, &size)
}
