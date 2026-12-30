// Package picture draws PNG and JPEG pictures into PDF files.
package picture

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // for image.Decode
	"image/png"

	"github.com/signintech/gopdf"
)

// Draw puts a picture in the middle of a rectangle, as large as its proportions allow.
func Draw(pdf *gopdf.GoPdf, data []byte, x, y, w, h float64) error {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("read the picture: %w", err)
	}
	scale := min(w/float64(config.Width), h/float64(config.Height))
	size := gopdf.Rect{W: float64(config.Width) * scale, H: float64(config.Height) * scale}
	x += (w - size.W) / 2
	y += (h - size.H) / 2

	if drawBytes(pdf, data, x, y, size) == nil {
		return nil
	}
	// gopdf reads fewer kinds than a browser, for example no PNG with 16 bits or with interlacing.
	plain, err := convert(data)
	if err != nil {
		return fmt.Errorf("convert the picture: %w", err)
	}
	if err := drawBytes(pdf, plain, x, y, size); err != nil {
		return fmt.Errorf("draw the picture: %w", err)
	}
	return nil
}

func drawBytes(pdf *gopdf.GoPdf, data []byte, x, y float64, size gopdf.Rect) error {
	holder, err := gopdf.ImageHolderByBytes(data) // its id is a hash: the same picture gets into the file once
	if err != nil {
		return err
	}
	return pdf.ImageByHolder(holder, x, y, &size)
}

// convert makes a PNG with 8 bits and without interlacing.
func convert(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	plain := image.NewNRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(plain, plain.Bounds(), img, img.Bounds().Min, draw.Src)
	var out bytes.Buffer
	err = png.Encode(&out, plain)
	return out.Bytes(), err
}
