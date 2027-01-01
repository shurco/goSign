package picture

import (
	"bytes"
	"image"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

func TestTooManyScans(t *testing.T) {
	for scans, want := range map[int]bool{1: false, maxScans: false, maxScans + 1: true, 20000: true} {
		data := testpdf.ScannedJPEG(t, scans)
		if got := TooManyScans(data); got != want {
			t.Errorf("%d scans: %t, want %t", scans, got, want)
		}
	}
	// The decoder takes such a file, so only this check refuses it.
	if _, _, err := image.Decode(bytes.NewReader(testpdf.ScannedJPEG(t, maxScans+1))); err != nil {
		t.Errorf("decode: %v", err)
	}
	if other := bytes.Repeat([]byte{0xff, 0xda}, maxScans+1); TooManyScans(other) {
		t.Error("only a JPEG has scans")
	}
}
