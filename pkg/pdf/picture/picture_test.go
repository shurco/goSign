package picture

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"testing"

	"github.com/signintech/gopdf"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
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
			if err := Draw(pdf, data, 10, 10, 100, 100, nil); err != nil {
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
	if err := Draw(pdf, []byte("text"), 0, 0, 10, 10, nil); err == nil {
		t.Error("no error")
	}
}

// halfNoise is transparent on the left and full of random colors on the right.
func halfNoise(w, h int) *image.NRGBA {
	img, random := image.NewNRGBA(image.Rect(0, 0, w, h)), rand.New(rand.NewPCG(1, 2))
	for y := range h {
		for x := w / 2; x < w; x++ {
			img.Set(x, y, color.NRGBA{R: byte(random.Uint32()), G: byte(random.Uint32()), B: byte(random.Uint32()), A: 255})
		}
	}
	return img
}

// The finished file has to stay under the limit of the engine, whatever the signers upload.
func TestDraw_Shrinks(t *testing.T) {
	var asPNG, asJPEG, line bytes.Buffer
	for _, err := range []error{
		png.Encode(&asPNG, halfNoise(900, 450)), jpeg.Encode(&asJPEG, halfNoise(900, 450), &jpeg.Options{Quality: 100}), png.Encode(&line, halfNoise(5000, 1)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		data     []byte
		w, h     float64 // of the place
		want     image.Point
		pictures int // a transparent one has a mask
		filter   string
	}{
		"png":            {asPNG.Bytes(), 150, 100, image.Pt(313, 157), 2, "/FlateDecode"},
		"jpeg":           {asJPEG.Bytes(), 150, 100, image.Pt(313, 157), 1, "/DCTDecode"},
		"large place":    {asPNG.Bytes(), 500, 500, image.Pt(900, 450), 2, "/FlateDecode"},
		"line":           {line.Bytes(), 150, 100, image.Pt(313, 1), 2, "/FlateDecode"},
		"place of a dot": {asPNG.Bytes(), 0.1, 0.1, image.Pt(1, 1), 2, "/FlateDecode"},
	} {
		t.Run(name, func(t *testing.T) {
			pdf := new(gopdf.GoPdf)
			pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
			pdf.AddPage()
			if err := Draw(pdf, tc.data, 10, 10, tc.w, tc.h, nil); err != nil {
				t.Fatal(err)
			}
			file, err := pdf.GetBytesPdfReturnErr()
			if err != nil {
				t.Fatal(err)
			}
			pictures := testpdf.Pictures(t, file)
			if len(pictures) != tc.pictures || pictures[0].Bounds().Size() != tc.want || !bytes.Contains(file, []byte(tc.filter)) {
				t.Fatalf("%d pictures, the first with %v, want %d with %v and %s", len(pictures), pictures[0].Bounds(), tc.pictures, tc.want, tc.filter)
			}
			if tc.pictures == 2 && tc.want.X > 1 {
				gray := func(x int) uint8 { return color.GrayModel.Convert(pictures[1].At(x, 0)).(color.Gray).Y }
				if left, right := gray(0), gray(tc.want.X-1); left != 0 || right != 255 {
					t.Errorf("mask = %d and %d, want a transparent left side", left, right)
				}
			}
		})
	}
}

// A stamp can stand on every page.
func TestDraw_Cache(t *testing.T) {
	var large, other bytes.Buffer
	for out, img := range map[*bytes.Buffer]image.Image{&large: halfNoise(900, 450), &other: halfNoise(800, 400)} {
		if err := png.Encode(out, img); err != nil {
			t.Fatal(err)
		}
	}
	cache := Cache{}
	draw := func(data []byte, width float64, want int) {
		t.Helper()
		pdf := new(gopdf.GoPdf)
		pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
		pdf.AddPage()
		if err := Draw(pdf, data, 10, 10, width, 100, cache); err != nil {
			t.Fatal(err)
		}
		if len(cache) != want {
			t.Errorf("%d pictures are kept, want %d", len(cache), want)
		}
	}
	draw(large.Bytes(), 150, 1)
	for key := range cache {
		cache[key] = other.Bytes() // shows that the second place takes what is kept
	}
	pdf := new(gopdf.GoPdf)
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	pdf.AddPage()
	if err := Draw(pdf, large.Bytes(), 50, 50, 150, 100, cache); err != nil {
		t.Fatal(err)
	}
	file, err := pdf.GetBytesPdfReturnErr()
	if err != nil {
		t.Fatal(err)
	}
	if got := testpdf.Pictures(t, file)[0].Bounds().Size(); got != image.Pt(800, 400) {
		t.Errorf("picture = %v, want the kept one", got)
	}
	draw(large.Bytes(), 100, 2)
	draw(other.Bytes(), 150, 3)
}

func TestShrink_Mean(t *testing.T) {
	from := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i, v := range []uint8{0, 100, 200, 100, 200, 10} {
		from.Pix[4*i], from.Pix[4*i+3] = v, 255
	}
	to := shrink(from, 2, 1) // the first pixel is for one column, the second for two
	if got, want := to.Pix, []uint8{50, 0, 0, 255, 128, 0, 0, 255}; !bytes.Equal(got, want) {
		t.Errorf("pixels = %v, want %v", got, want)
	}
	if shrink(from, 3, 2) != from {
		t.Error("a picture of the right size is copied")
	}
}
