package picture

import (
	"bytes"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
)

const jpegQuality = 90

// Resize writes the picture anew with this size, which is not larger than its own. The format is the one of a JPEG or
// a PNG with 8 bits and without interlacing. Nothing of the file but the pixels is kept.
func Resize(data []byte, format string, w, h int) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// The colors of image.RGBA are multiplied with the alpha value: a transparent pixel adds no color to a mean.
	plain := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(plain, plain.Bounds(), img, img.Bounds().Min, draw.Src)

	var out bytes.Buffer
	if format == "jpeg" {
		err = jpeg.Encode(&out, shrink(plain, w, h), &jpeg.Options{Quality: jpegQuality})
	} else {
		err = png.Encode(&out, shrink(plain, w, h))
	}
	return out.Bytes(), err
}

// shrink gives each pixel the mean of the pixels that it stands for.
func shrink(from *image.RGBA, w, h int) *image.RGBA {
	fromW, fromH := from.Bounds().Dx(), from.Bounds().Dy()
	if w == fromW && h == fromH {
		return from
	}
	to := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		top, bottom := y*fromH/h, (y+1)*fromH/h
		for x := range w {
			left, right := x*fromW/w, (x+1)*fromW/w
			var sum [4]int
			for row := top; row < bottom; row++ {
				for i := from.PixOffset(left, row); i < from.PixOffset(right, row); i += 4 {
					for c := range sum {
						sum[c] += int(from.Pix[i+c])
					}
				}
			}
			count := (bottom - top) * (right - left)
			for c := range sum {
				to.Pix[to.PixOffset(x, y)+c] = uint8((sum[c] + count/2) / count) //nolint:gosec // a mean of bytes
			}
		}
	}
	return to
}
