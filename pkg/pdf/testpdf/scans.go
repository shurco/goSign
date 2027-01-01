package testpdf

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"
)

// ScannedJPEG is a small gray JPEG that has its one scan this many times. A decoder reads it like any other.
func ScannedJPEG(t testing.TB, scans int) []byte {
	t.Helper()

	var out bytes.Buffer
	if err := jpeg.Encode(&out, image.NewGray(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	data, end := out.Bytes(), out.Len()-2 // the marker of the end of the picture
	from := bytes.Index(data, []byte{0xff, 0xda})
	file := append(bytes.Clone(data[:from]), bytes.Repeat(data[from:end], scans)...)
	return append(file, data[end:]...)
}
