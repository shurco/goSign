package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/internal/testutil/mailbox"
	"github.com/shurco/gosign/pkg/appdir"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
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

	// It stays: finished documents are built in the background, also after the end of the test.
	if config.Data().AppURL != testAppURL {
		config.Data().AppURL = testAppURL
	}

	cfg := config.Default()
	cfg.AppURL = testAppURL
	store := files.New(pool, queries.NewSettingQueries(pool), appdir.LcFiles(), time.Now)
	return deps{cfg: cfg, pool: pool, files: store, engine: testpdf.Engine(t), assetsDir: t.TempDir()}
}

// The app of the server answers without a listening port, a worker or SMTP.
func TestNewApp_Health(t *testing.T) {
	app := newApp(testDeps(t))

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/health", nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	const want = `{"success":true,"message":"Pong","data":{"jobs":"ok","worker":"unavailable"}}`
	if got := strings.TrimSpace(string(body)); resp.StatusCode != http.StatusOK || got != want {
		t.Errorf("got %d %s, want 200 %s", resp.StatusCode, got, want)
	}
}
