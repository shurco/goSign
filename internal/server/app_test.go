package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/config"
	public "github.com/shurco/gosign/internal/handlers/public"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/testutil"
)

const testAppURL = "https://app.example.com"

// testDeps returns deps of an app on a test database, and puts back after the test
// the globals that newApp sets.
func testDeps(t *testing.T) deps {
	t.Helper()

	pool := testutil.NewTestDB(t)
	prev := queries.DB
	t.Cleanup(func() {
		queries.DB = prev
		public.SetAuthMailer(&services.AuthMailer{})
		middleware.SetAPIKeyValidator(nil)
	})

	cfg := config.Default()
	cfg.AppURL = testAppURL
	return deps{
		cfg: cfg, pool: pool, assetsDir: t.TempDir(),
		notifications: initNotificationService(queries.NewSettingQueries(pool)),
	}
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

	const want = `{"success":true,"message":"Pong","data":{"jobs":{"dead":0,"oldest_overdue_seconds":0},"worker":"unavailable"}}`
	if got := strings.TrimSpace(string(body)); resp.StatusCode != http.StatusOK || got != want {
		t.Errorf("got %d %s, want 200 %s", resp.StatusCode, got, want)
	}
}
