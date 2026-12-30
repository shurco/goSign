package picture

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/signintech/gopdf"
)

// Pictures that a browser shows and that pass the check of the answers must all get on the paper.
func TestDraw_Kinds(t *testing.T) {
	bounds := image.Rect(0, 0, 40, 10)
	fill := func(img draw.Image) image.Image {
		draw.Draw(img, bounds, image.NewUniform(color.NRGBA{B: 200, A: 255}), image.Point{}, draw.Src)
		return img
	}
	encode := func(write func(*bytes.Buffer) error) []byte {
		var out bytes.Buffer
		if err := write(&out); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	asPNG := func(img image.Image) []byte {
		return encode(func(out *bytes.Buffer) error { return png.Encode(out, img) })
	}
	clear := image.NewNRGBA(bounds)
	clear.Set(1, 1, color.NRGBA{B: 200, A: 120})

	for name, data := range map[string][]byte{
		"jpeg":        encode(func(out *bytes.Buffer) error { return jpeg.Encode(out, fill(image.NewRGBA(bounds)), nil) }),
		"png":         asPNG(fill(image.NewRGBA(bounds))),
		"transparent": asPNG(clear),
		"gray":        asPNG(fill(image.NewGray(bounds))),
		"palette":     asPNG(fill(image.NewPaletted(bounds, color.Palette{color.White, color.NRGBA{B: 200, A: 255}}))),
		"16 bit":      asPNG(fill(image.NewRGBA64(bounds))),
	} {
		t.Run(name, func(t *testing.T) {
			pdf := new(gopdf.GoPdf)
			pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
			pdf.AddPage()
			if err := Draw(pdf, data, 10, 10, 100, 100); err != nil {
				t.Fatal(err)
			}
			file, err := pdf.GetBytesPdfReturnErr()
			if err != nil || !bytes.Contains(file, []byte("/Subtype /Image")) {
				t.Errorf("the file has no picture, %v", err)
			}
		})
	}
}

func TestDraw_NoPicture(t *testing.T) {
	pdf := new(gopdf.GoPdf)
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	pdf.AddPage()
	if err := Draw(pdf, []byte("text"), 0, 0, 10, 10); err == nil {
		t.Error("no error")
	}
}
