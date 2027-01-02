package web

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gofiber/fiber/v3"
)

const indexPage = "<!doctype html><title>Firmisto</title>"

var built = fstest.MapFS{
	"index.html":                 {Data: []byte(indexPage)},
	"embed.js":                   {Data: []byte("embed")},
	"_app/version.json":          {Data: []byte("{}")},
	"_app/immutable/entry.a1.js": {Data: []byte("entry")},
}

// get asks an app that serves dist, with the headers that helmet puts on every answer.
func get(t *testing.T, dist fs.FS, frame func(fiber.Ctx) []string, method, path string) (*http.Response, string) {
	t.Helper()

	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		c.Set("Cross-Origin-Embedder-Policy", "require-corp")
		c.Set("Cross-Origin-Opener-Policy", "same-origin")
		c.Set("Cross-Origin-Resource-Policy", "same-origin")
		c.Set(fiber.HeaderReferrerPolicy, "no-referrer")
		return c.Next()
	})
	app.Use(Handler(dist, Source{}, frame))
	app.Use(func(c fiber.Ctx) error { return c.Status(fiber.StatusNotFound).SendString("the API answers") })

	resp, err := app.Test(httptest.NewRequest(method, path, nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(body)
}

func TestWeb_DeepLinkServesIndex(t *testing.T) {
	for _, path := range []string{"/", "/index.html", "/templates/1/edit", "/s/token", "/_app", "/missing.png", "/%2e%2e/go.mod"} {
		resp, body := get(t, built, nil, http.MethodGet, path)
		if resp.StatusCode != http.StatusOK || body != indexPage || resp.Header.Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%s: %d %q %q, want the index", path, resp.StatusCode, resp.Header.Get("Content-Type"), body)
		}
		if cache := resp.Header.Get("Cache-Control"); cache != "no-cache" {
			t.Errorf("%s: Cache-Control = %q, want no-cache", path, cache)
		}
	}
}

func TestWeb_Files(t *testing.T) {
	const year = "public, max-age=31536000, immutable"
	for path, want := range map[string]struct{ body, cache string }{
		"/_app/immutable/entry.a1.js": {"entry", year},
		"/_app/version.json":          {"{}", "no-cache"},
		"/embed.js":                   {"embed", "no-cache"},
	} {
		resp, body := get(t, built, nil, http.MethodGet, path)
		if resp.StatusCode != http.StatusOK || body != want.body || resp.Header.Get("Cache-Control") != want.cache {
			t.Errorf("%s: %d %q with Cache-Control %q, want %q and %q", path, resp.StatusCode, body, resp.Header.Get("Cache-Control"), want.body, want.cache)
		}
	}
}

// The HTML of the app is not a script of an old build.
func TestWeb_MissingBuildFile(t *testing.T) {
	if resp, body := get(t, built, nil, http.MethodGet, "/_app/immutable/old.js"); resp.StatusCode != http.StatusNotFound || body == indexPage {
		t.Errorf("got %d %q, want 404", resp.StatusCode, body)
	}
}

func TestWeb_APIUnknownStaysJSON(t *testing.T) {
	for _, tt := range []struct{ method, path string }{
		{http.MethodGet, "/v1"},
		{http.MethodGet, "/v1/unknown"},
		{http.MethodGet, "/V1/unknown"},
		{http.MethodGet, "//v1/unknown"},
		{http.MethodPost, "/templates"},
	} {
		if resp, body := get(t, built, nil, tt.method, tt.path); resp.StatusCode != http.StatusNotFound || body != "the API answers" {
			t.Errorf("%s %s: %d %q, want it left to the API", tt.method, tt.path, resp.StatusCode, body)
		}
	}
}

func TestWeb_DefaultFrameNone(t *testing.T) {
	resp, _ := get(t, built, nil, http.MethodGet, "/templates")
	for header, want := range map[string]string{
		"Content-Security-Policy":      "frame-ancestors 'none'",
		"X-Frame-Options":              "SAMEORIGIN",
		"X-Content-Type-Options":       "nosniff",
		"Referrer-Policy":              "strict-origin-when-cross-origin",
		"Permissions-Policy":           "camera=(), microphone=(), geolocation=()",
		"Cross-Origin-Embedder-Policy": "",
		"Cross-Origin-Opener-Policy":   "",
		"Cross-Origin-Resource-Policy": "",
	} {
		if got := resp.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

// The token of a signing link is in the path, and the app and the API are one origin.
func TestWeb_TokenPathSendsNoReferrer(t *testing.T) {
	for _, path := range []string{"/s/token", "/embed/token"} {
		resp, _ := get(t, built, nil, http.MethodGet, path)
		if got := resp.Header.Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("%s: Referrer-Policy = %q, want no-referrer", path, got)
		}
	}
}

func TestWeb_FrameListReplacesXFrameOptions(t *testing.T) {
	frame := func(c fiber.Ctx) []string { return []string{"https://a.example.com", "https://b.example.com"} }

	resp, _ := get(t, built, frame, http.MethodGet, "/embed/token")

	if got := resp.Header.Get("Content-Security-Policy"); got != "frame-ancestors https://a.example.com https://b.example.com" {
		t.Errorf("Content-Security-Policy = %q", got)
	}
	if got := resp.Header.Get("X-Frame-Options"); got != "" {
		t.Errorf("X-Frame-Options = %q, want none: a browser without CSP would refuse the frame", got)
	}
}

// Only .gitkeep is embedded when the server is built without the web app.
func TestWeb_BuildWithoutDist(t *testing.T) {
	resp, body := get(t, fstest.MapFS{".gitkeep": {}}, nil, http.MethodGet, "/templates")

	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "bun run build") {
		t.Errorf("got %d %q, want the page that tells how to build the web app", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
		t.Errorf("Content-Security-Policy = %q", got)
	}
	if _, err := fs.ReadDir(Dist(), "."); err != nil {
		t.Errorf("Dist: %v", err)
	}
}
