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

const testPeer = "0.0.0.0" // the sender of every request of app.Test

// clientIPLog sends a request with every header, "" sends none, and returns the log.
func clientIPLog(t *testing.T, trusted string, headers ...string) string {
	t.Helper()

	var buf bytes.Buffer
	logger := zerolog.New(&buf)
	app := fiber.New()
	app.Use(clientIP(&logger, []netip.Prefix{netip.MustParsePrefix(trusted)}))
	app.Get("/", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	for _, header := range headers {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			req.Header.Set("X-Forwarded-For", header)
		}
		if _, err := app.Test(req); err != nil {
			t.Fatalf("app.Test: %v", err)
		}
	}
	return buf.String()
}

// When all clients of a proxy get one address, the log says why.
func TestClientIP_Warning(t *testing.T) {
	const (
		notTrusted   = "FIRMISTO_TRUSTED_PROXIES"
		notAnAddress = "not an IP address"
	)

	tests := []struct {
		name, trusted, header string
		sender, text          string // empty: no warning
	}{
		{"direct, no header", "198.51.100.7/32", "", "", ""},
		{"direct", "198.51.100.7/32", "203.0.113.9", testPeer, notTrusted},
		{"one proxy", testPeer + "/32", "203.0.113.9", "", ""},
		{"a proxy that is not trusted before nginx", testPeer + "/32", "203.0.113.9, 198.51.100.7", "198.51.100.7", notTrusted},
		{"garbage from a trusted proxy", testPeer + "/32", "203.0.113.9:4711", testPeer, notAnAddress},
		{"garbage from a trusted proxy before nginx", "0.0.0.0/1", "203.0.113.9:4711, 100.64.0.7", "100.64.0.7", notAnAddress}, // both are in the subnet
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := clientIPLog(t, tt.trusted, tt.header, tt.header)
			if tt.sender == "" {
				if got != "" {
					t.Errorf("log = %s, want nothing", got)
				}
				return
			}
			if strings.Count(got, "\n") != 1 || !strings.Contains(got, `"level":"warn"`) ||
				!strings.Contains(got, `"sender":"`+tt.sender+`"`) || !strings.Contains(got, tt.text) {
				t.Errorf("log = %s, want one warning about %s with %q", got, tt.sender, tt.text)
			}
			if strings.Contains(got, "203.0.113.9") {
				t.Errorf("log = %s, it has the content of the header", got)
			}
		})
	}
}

// Anybody can cause the warning about an address that is not trusted.
func TestClientIP_WarningsApart(t *testing.T) {
	got := clientIPLog(t, testPeer+"/32", "6.6.6.6, 203.0.113.9", "unknown")
	if strings.Count(got, "\n") != 2 {
		t.Errorf("log = %s, want both warnings", got)
	}
}
