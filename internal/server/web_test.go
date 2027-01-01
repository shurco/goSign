package server

import (
	"net/http"
	"strings"
	"testing"
)

// The server has the web app and the API on one address. What the pages say depends on whether the
// web app was built into this test binary, so only the headers are checked.
func TestWeb(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)

	for path, want := range map[string]struct{ frame, xFrame, referrer string }{
		"/":                 {"frame-ancestors 'none'", "SAMEORIGIN", "strict-origin-when-cross-origin"},
		"/templates/1/edit": {"frame-ancestors 'none'", "SAMEORIGIN", "strict-origin-when-cross-origin"},
		"/S/token":          {"frame-ancestors 'none'", "SAMEORIGIN", "no-referrer"},
		// A token that opens nothing; for a real one see TestEmbed_FrameAncestorsPerOrg.
		"/s/token":     {"frame-ancestors 'none'", "SAMEORIGIN", "no-referrer"},
		"/embed/token": {"frame-ancestors 'none'", "SAMEORIGIN", "no-referrer"},
	} {
		got := app.send(t, auth{}, http.MethodGet, path, "")
		if got.status != http.StatusOK || !strings.HasPrefix(got.header.Get("Content-Type"), "text/html") {
			t.Errorf("%s: %d %s, want the web app", path, got.status, got.header.Get("Content-Type"))
		}
		for header, value := range map[string]string{
			"Content-Security-Policy":      want.frame,
			"X-Frame-Options":              want.xFrame,
			"Referrer-Policy":              want.referrer,
			"X-Content-Type-Options":       "nosniff",
			"Permissions-Policy":           "camera=(), microphone=(), geolocation=()",
			"Cross-Origin-Resource-Policy": "",
		} {
			if have := got.header.Get(header); have != value {
				t.Errorf("%s: %s = %q, want %q", path, header, have, value)
			}
		}
	}

	if got := app.send(t, auth{}, http.MethodGet, "/v1/unknown", ""); got.status != http.StatusNotFound || got.Code != "not_found" {
		t.Errorf("/v1/unknown: %d %s, want the JSON 404", got.status, got.body)
	}
}
