package web

import (
	"net/http"
	"os"
	"regexp"
	"testing"
	"testing/fstest"
)

// Every icon that the head of the pages names is a file of the web app, and is sent as a picture.
func TestWeb_Icons(t *testing.T) {
	const static = "../../web/private/static/"
	page, err := os.ReadFile("../../web/private/src/app.html")
	if err != nil {
		t.Fatal(err)
	}
	links := regexp.MustCompile(`href="%sveltekit\.assets%/([^"]+)"`).FindAllStringSubmatch(string(page), -1)
	types := map[string]string{"favicon.ico": "image/x-icon", "favicon.svg": "image/svg+xml; charset=utf-8", "apple-touch-icon.png": "image/png"}
	if len(links) != len(types) {
		t.Fatalf("app.html names %d icons, want %d", len(links), len(types))
	}
	for _, link := range links {
		data, err := os.ReadFile(static + link[1])
		if err != nil {
			t.Error(err)
			continue
		}
		resp, body := get(t, fstest.MapFS{"index.html": {Data: []byte(indexPage)}, link[1]: {Data: data}}, nil, http.MethodGet, "/"+link[1])
		if resp.StatusCode != http.StatusOK || body != string(data) || resp.Header.Get("Content-Type") != types[link[1]] {
			t.Errorf("%s: %d %q, want the file as %q", link[1], resp.StatusCode, resp.Header.Get("Content-Type"), types[link[1]])
		}
	}
}
