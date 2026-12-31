package testpdf

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/skip2/go-qrcode"
)

// Pictures are the pictures in a PDF, the masks of transparent ones too.
func Pictures(t testing.TB, pdf []byte) []image.Image {
	t.Helper()
	dir := t.TempDir()
	poppler(t, "pdfimages", pdf, "-png", "-", filepath.Join(dir, "picture"))
	files, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil {
		t.Fatal(err)
	}
	pictures := make([]image.Image, len(files))
	for i, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		pictures[i] = decode(t, data)
	}
	return pictures
}

// HasQR reports whether the PDF has the QR code of the address, drawn as on the page of signatures.
func HasQR(t testing.TB, pdf []byte, address string) bool {
	t.Helper()
	data, err := qrcode.Encode(address, qrcode.Medium, 256)
	if err != nil {
		t.Fatal(err)
	}
	code := decode(t, data)
	return slices.ContainsFunc(Pictures(t, pdf), func(picture image.Image) bool { return sameDots(picture, code) })
}

func decode(t testing.TB, data []byte) image.Image {
	t.Helper()
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return picture
}

// sameDots compares two pictures that have only black and white.
func sameDots(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	isBlack := func(img image.Image, x, y int) bool {
		return color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y < 128
	}
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			if isBlack(a, x, y) != isBlack(b, x, y) {
				return false
			}
		}
	}
	return true
}
