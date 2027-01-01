package brand

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"runtime"
	"testing"

	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

func encoded(t *testing.T, format string, width, height int) []byte {
	t.Helper()

	var out bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	var err error
	switch format {
	case "png":
		err = png.Encode(&out, img)
	case "jpeg":
		err = jpeg.Encode(&out, img, nil)
	case "gif":
		err = gif.Encode(&out, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// claiming is a PNG whose header names another size than the one of its pixels.
func claiming(t *testing.T, width, height uint32) []byte {
	t.Helper()

	data := encoded(t, "png", 1, 1)
	// 8 bytes of signature, 4 of length, then the IHDR chunk: its name, the size, 5 bytes and the checksum.
	binary.BigEndian.PutUint32(data[16:], width)
	binary.BigEndian.PutUint32(data[20:], height)
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

func TestLogo(t *testing.T) {
	for name, tt := range map[string]struct {
		format                      string
		width, height, wantW, wantH int
	}{
		"small stays":  {"png", 120, 40, 120, 40},
		"tall shrinks": {"png", 1000, 2000, 200, 400},
		"wide stays":   {"jpeg", 2000, 300, 2000, 300},
		"thin keeps 1": {"png", 1, 2000, 1, 400},
		"JPEG shrinks": {"jpeg", 800, 800, 400, 400},
	} {
		got, err := Logo(encoded(t, tt.format, tt.width, tt.height))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(got.Data))
		if err != nil || format != tt.format || got.MIME != "image/"+tt.format ||
			config.Width != tt.wantW || config.Height != tt.wantH || got.Width != tt.wantW || got.Height != tt.wantH {
			t.Errorf("%s: %s %dx%d (%s %dx%d, %v), want %s %dx%d", name, got.MIME, got.Width, got.Height, format, config.Width, config.Height, err, tt.format, tt.wantW, tt.wantH)
		}
	}
}

func TestLogo_RejectsSVGAndPolyglot(t *testing.T) {
	const script = `<script>alert(1)</script>`
	svg := `<svg xmlns="http://www.w3.org/2000/svg">` + script + `</svg>`
	for name, data := range map[string][]byte{
		"SVG":                   []byte(svg),
		"SVG as XML":            []byte(`<?xml version="1.0"?>` + svg),
		"HTML":                  []byte("<!DOCTYPE html>" + script),
		"SVG behind PNG header": []byte("\x89PNG\r\n\x1a\n" + svg),
		"GIF":                   encoded(t, "gif", 2, 2),
		"empty":                 nil,
		"too many bytes":        append(encoded(t, "png", 1, 1), make([]byte, MaxLogoBytes)...),
	} {
		if _, err := Logo(data); !errors.Is(err, ErrLogo) {
			t.Errorf("%s: %v, want ErrLogo", name, err)
		}
	}
	// A picture that is also something else loses the rest.
	for _, format := range []string{"png", "jpeg"} {
		got, err := Logo(append(encoded(t, format, 8, 8), script...))
		if err != nil {
			t.Fatalf("%s with a script behind it: %v", format, err)
		}
		if bytes.Contains(got.Data, []byte(script)) {
			t.Errorf("%s keeps what is behind the picture", format)
		}
	}
}

// The size comes from the header: the pixels of such a file would take gigabytes of memory.
func TestLogo_HugeDimensionsRejected(t *testing.T) {
	for name, data := range map[string][]byte{
		"both": claiming(t, 30000, 30000), "wide": claiming(t, 2001, 1), "tall": claiming(t, 1, 2001),
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := Logo(data)
		runtime.ReadMemStats(&after)
		if !errors.Is(err, ErrLogo) {
			t.Errorf("%s: %v, want ErrLogo", name, err)
		}
		if took := after.TotalAlloc - before.TotalAlloc; took > 1<<20 {
			t.Errorf("%s: %d bytes of memory, the pixels were read", name, took)
		}
	}
}

func TestLogo_ManyScansRejected(t *testing.T) {
	if _, err := Logo(testpdf.ScannedJPEG(t, 1000)); !errors.Is(err, ErrLogo) {
		t.Errorf("%v, want ErrLogo", err)
	}
}

// A file with one byte for a pixel is written with four, and then it is too large for a logo.
func TestLogo_LargeResultRejected(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 0))
	colors := make(color.Palette, 256)
	for i := range colors {
		colors[i] = color.NRGBA{R: byte(random.Uint32()), G: byte(random.Uint32()), B: byte(random.Uint32()), A: 255}
	}
	img := image.NewPaletted(image.Rect(0, 0, 2000, 400), colors)
	for i := range img.Pix {
		img.Pix[i] = byte(random.Uint32())
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil || out.Len() > MaxLogoBytes {
		t.Fatalf("the file has %d bytes, %v, want one that may be uploaded", out.Len(), err)
	}
	if _, err := Logo(out.Bytes()); !errors.Is(err, ErrLogo) {
		t.Errorf("%v, want ErrLogo", err)
	}
}

func TestUnsafeName(t *testing.T) {
	for name, want := range map[string]bool{
		"Acme": false, "شرکت\u200cها": false, "क्\u200dष": false,
		"a\nb": true, "Acme \u202etxt.exe": true, "a\u2066b": true, "a\u200fb": true,
	} {
		if got := UnsafeName(name); got != want {
			t.Errorf("%q: %t, want %t", name, got, want)
		}
	}
}
