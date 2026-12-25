package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog"
)

// Behind a proxy that is not trusted all clients have one address, and the log says why.
func TestClientIP_Warning(t *testing.T) {
	const peer = "0.0.0.0" // of app.Test

	tests := []struct {
		name, trusted, header string
		sender                string // empty: no warning
	}{
		{"direct, no header", "198.51.100.7/32", "", ""},
		{"direct", "198.51.100.7/32", "203.0.113.9", peer},
		{"one proxy", peer + "/32", "203.0.113.9", ""},
		{"a proxy that is not trusted before nginx", peer + "/32", "203.0.113.9, 198.51.100.7", "198.51.100.7"},
		{"garbage from a trusted proxy", peer + "/32", "203.0.113.9, unknown", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := zerolog.New(&buf)
			app := fiber.New()
			app.Use(clientIP(&logger, []netip.Prefix{netip.MustParsePrefix(tt.trusted)}))
			app.Get("/", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

			for range 2 {
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				if tt.header != "" {
					req.Header.Set("X-Forwarded-For", tt.header)
				}
				if _, err := app.Test(req); err != nil {
					t.Fatalf("app.Test: %v", err)
				}
			}

			got := buf.String()
			if tt.sender == "" {
				if got != "" {
					t.Errorf("log = %s, want nothing", got)
				}
				return
			}
			if strings.Count(got, "\n") != 1 || !strings.Contains(got, `"level":"warn"`) ||
				!strings.Contains(got, `"sender":"`+tt.sender+`"`) || !strings.Contains(got, "GOSIGN_TRUSTED_PROXIES") {
				t.Errorf("log = %s, want one warning about %s", got, tt.sender)
			}
			if strings.Contains(got, "203.0.113.9") {
				t.Errorf("log = %s, it has the content of the header", got)
			}
		})
	}
}
