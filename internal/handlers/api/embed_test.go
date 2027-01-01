package api

import (
	"strings"
	"testing"
)

func TestEmbedOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://app.example.com":       "https://app.example.com",
		"HTTPS://App.Example.COM":       "https://app.example.com",
		"https://app.example.com:443":   "https://app.example.com",
		"https://app.example.com:8443":  "https://app.example.com:8443",
		"https://*.example.com":         "https://*.example.com",
		"https://*.example.com:8443":    "https://*.example.com:8443",
		"https://localhost:3000":        "https://localhost:3000",
		"http://localhost":              "http://localhost",
		"http://localhost:80":           "http://localhost",
		"http://localhost:5173":         "http://localhost:5173",
		"https://192.168.0.10":          "https://192.168.0.10",
		"https://xn--e1afmkfd.xn--p1ai": "https://xn--e1afmkfd.xn--p1ai",
		"https://my-app.example.co.uk":  "https://my-app.example.co.uk",
	} {
		if got, ok := embedOrigin(in); !ok || got != want {
			t.Errorf("embedOrigin(%q) = %q, %v, want %q", in, got, ok, want)
		}
	}

	for _, in := range []string{
		"", "*", "https://*", "https://*.com", "https://app.*.com", "https://*app.example.com", "https://*.*.example.com",
		"http://example.com", "http://127.0.0.1", "http://*.example.com", "http://localhost.example.com",
		"https://example.com/", "https://example.com/path", "https://example.com?x=1", "https://example.com#f",
		"https://user@example.com", "https://example.com\n", "https://example.com\r\nX-Test: 1",
		"https://a.example https://b.example", "https://a.example;script-src *", "https://a.example,b.example",
		"javascript:alert(1)", "data:text/html,x", "example.com", "//example.com", "https://", "https:example.com",
		"https://-a.example", "https://a-.example", "https://a..example", "https://example.com.", "https://a_b.example",
		"https://example.com:", "https://example.com:0", "https://example.com:65536", "https://example.com:0443",
		"https://пример.рф", "https://bankİ.example", "https://\u212aank.example", "https://[::1]", "'none'", "'self'", " https://example.com", "https://example.com ",
		"https://" + strings.Repeat("a", 100) + ".example",
	} {
		if got, ok := embedOrigin(in); ok {
			t.Errorf("embedOrigin(%q) = %q, want a refusal", in, got)
		}
	}
}
