package audit

import (
	"strings"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

func TestAudit_Brand(t *testing.T) {
	in := sample(1)
	in.Brand = Brand{Name: "Studio Жук", Color: "#123456", Logo: noise(t, 1)}
	pdf := render(t, in)
	text := unspaced(testpdf.Text(t, pdf))
	for _, want := range []string{"StudioЖук", unspaced(textVia)} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %s", want, text)
		}
	}
	if got := len(testpdf.Pictures(t, pdf)); got != 2 {
		t.Errorf("%d pictures, want the logo and the QR code", got)
	}
	// The line stays without a brand.
	if text := unspaced(testpdf.Text(t, render(t, sample(1)))); !strings.Contains(text, unspaced(textVia)) {
		t.Errorf("no line of Firmisto in %s", text)
	}
}

func TestInkOf(t *testing.T) {
	for color, want := range map[string]tone{
		"": ink, "#123456": {0x12, 0x34, 0x56}, "123456": ink, "#fff": ink, "#zzzzzz": ink,
	} {
		if got := inkOf(Brand{Color: color}); got != want {
			t.Errorf("inkOf(%q) = %v, want %v", color, got, want)
		}
	}
}
