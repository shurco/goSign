package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
	"github.com/shurco/firmisto/pkg/appdir"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

const testAppURL = mailbox.AppURL

// testDeps returns deps of an app on a test database, and puts back after the test
// the globals that newApp sets.
func testDeps(t *testing.T) deps {
	t.Helper()

	pool := testutil.NewTestDB(t)
	prev := queries.DB
	t.Cleanup(func() {
		queries.DB = prev
		middleware.SetAPIKeyValidator(nil)
	})

	// It stays: the jobs read it.
	if config.Data().AppURL != testAppURL {
		config.Data().AppURL = testAppURL
	}

	cfg := config.Default()
	cfg.AppURL = testAppURL
	cfg.AllowedPrivateNets = config.Data().AllowedPrivateNets // the worker of the tests reads config.Data
	store := files.New(pool, queries.NewSettingQueries(pool), appdir.LcFiles(), time.Now)
	return deps{cfg: cfg, pool: pool, files: store, engine: testpdf.Engine(t)}
}

// The app of the server answers without a listening port, a worker or SMTP.
func TestNewApp_Health(t *testing.T) {
	app := newApp(testDeps(t))

	const want = `{"success":true,"message":"Pong","data":{"jobs":"ok","worker":"unavailable"}}`
	var got string
	for range 20 { // the handler gives the database half a second, and other tests keep it busy
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/health", nil), testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if got = fmt.Sprint(resp.StatusCode, " ", strings.TrimSpace(string(body))); got == "200 "+want {
			return
		}
	}
	t.Errorf("got %s, want 200 %s", got, want)
}
