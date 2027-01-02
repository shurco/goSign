package middleware

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Nothing may unpack a request: the check holds for every route, also for one added later.
func TestFiber_CompressedBody(t *testing.T) {
	logger := zerolog.Nop()
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	Fiber(app, &logging.Logger{Logger: &logger}, &config.Config{})
	reached := false
	app.Post("/any", func(c fiber.Ctx) error {
		reached = true
		return c.SendString(strings.Repeat("a", 4<<10))
	})

	var zipped bytes.Buffer
	w := gzip.NewWriter(&zipped)
	_, _ = w.Write([]byte(`{}`))
	_ = w.Close()

	for _, tt := range []struct {
		encoding, body string
		want           int
	}{
		{"", `{}`, http.StatusOK},
		{"identity", `{}`, http.StatusOK},
		{"Identity", `{}`, http.StatusOK},
		{"gzip", zipped.String(), http.StatusUnsupportedMediaType},
		{"x-gzip", zipped.String(), http.StatusUnsupportedMediaType},
		{"br", "x", http.StatusUnsupportedMediaType},
		{"deflate", "x", http.StatusUnsupportedMediaType},
		{"zstd", "x", http.StatusUnsupportedMediaType},
		{"identity, gzip", zipped.String(), http.StatusUnsupportedMediaType},
		{"gzip", "", http.StatusUnsupportedMediaType},
	} {
		reached = false
		req := httptest.NewRequest(http.MethodPost, "/any", strings.NewReader(tt.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Encoding", "gzip")
		if tt.encoding != "" {
			req.Header.Set("Content-Encoding", tt.encoding)
		}
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("%q: %v", tt.encoding, err)
		}
		if resp.StatusCode != tt.want || reached != (tt.want == http.StatusOK) {
			t.Errorf("%q: %d, handler reached = %t, want %d", tt.encoding, resp.StatusCode, reached, tt.want)
		}
		// The answer is still compressed for who asks for it.
		if got := resp.Header.Get("Content-Encoding"); tt.want == http.StatusOK && got != "gzip" {
			t.Errorf("%q: Content-Encoding of the answer = %q, want gzip", tt.encoding, got)
		}
	}
}

// The library joins all Content-Encoding headers into one list, so the check has to read every one of them.
func TestFiber_CompressedBody_RepeatedHeader(t *testing.T) {
	logger := zerolog.Nop()
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	Fiber(app, &logging.Logger{Logger: &logger}, &config.Config{})
	reached := false
	app.Post("/any", func(c fiber.Ctx) error {
		reached = true
		return nil
	})

	var zipped bytes.Buffer
	w := gzip.NewWriter(&zipped)
	_, _ = w.Write([]byte(`{}`))
	_ = w.Close()

	for _, encodings := range [][]string{{"identity", "gzip"}, {"gzip", "identity"}, {"", "gzip"}} {
		reached = false
		req := httptest.NewRequest(http.MethodPost, "/any", bytes.NewReader(zipped.Bytes()))
		for _, encoding := range encodings {
			req.Header.Add("content-encoding", encoding)
		}
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("%q: %v", encodings, err)
		}
		if resp.StatusCode != http.StatusUnsupportedMediaType || reached {
			t.Errorf("%q: %d, handler reached = %t, want 415", encodings, resp.StatusCode, reached)
		}
	}
}
