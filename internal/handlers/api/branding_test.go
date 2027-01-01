package api

import (
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// What the route does with a database is in internal/server/branding_test.go.
func TestBrandingHandler_InvalidBody(t *testing.T) {
	app := settingsApp(testutil.AdminUser)
	NewBrandingHandler(nil, nil, nil).RegisterRoutes(app.Group("/settings/branding"))

	if got := settingsStatus(t, app, http.MethodPut, "/settings/branding", `{"branding":"bad"}`); got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}
}
