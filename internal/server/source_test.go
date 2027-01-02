package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// Section 13 of the AGPL: everybody who uses Firmisto over a network is offered its source. Every
// page of the web app carries the address and the version, and the web app shows them as a link.
func TestSourceLink_Present(t *testing.T) {
	d := testDeps(t)
	d.cfg.SourceURL = `https://git.example.com/fork?a=1&b="2"`
	app := newApp(d)

	const want = `<meta name="firmisto-source" content="https://git.example.com/fork?a=1&amp;b=&#34;2&#34;" data-version="dev">`
	for _, path := range []string{"/s/token", "/embed/token", "/auth/signin", "/settings"} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil), testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if !strings.Contains(string(body), want) {
			t.Errorf("%s: no %s in %s", path, want, body)
		}
	}
}
