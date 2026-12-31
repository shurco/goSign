package files

import (
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestServe_Headers(t *testing.T) {
	const name = `Договор "A" 1.pdf`
	for mimeType, download := range map[string]bool{
		"image/png":       false,
		"image/jpeg":      false,
		"application/pdf": true,
		"image/svg+xml":   true, // it can run scripts
	} {
		app := fiber.New()
		app.Get("/", func(c fiber.Ctx) error {
			return Serve(c, []byte("content"), File{MIME: mimeType}, name)
		})
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil || string(body) != "content" {
			t.Errorf("%s: %q, %v", mimeType, body, err)
		}
		for header, want := range map[string]string{
			"Content-Type": mimeType, "X-Content-Type-Options": "nosniff", "Cross-Origin-Resource-Policy": "cross-origin",
		} {
			if got := resp.Header.Get(header); got != want {
				t.Errorf("%s: %s = %q, want %q", mimeType, header, got, want)
			}
		}
		disposition := resp.Header.Get("Content-Disposition")
		if !download {
			if disposition != "" {
				t.Errorf("%s: Content-Disposition = %q, want none", mimeType, disposition)
			}
			continue
		}
		kind, params, err := mime.ParseMediaType(disposition)
		if err != nil || kind != "attachment" || params["filename"] != name {
			t.Errorf("%s: Content-Disposition = %q, %v, want the name %q", mimeType, disposition, err, name)
		}
	}
}
