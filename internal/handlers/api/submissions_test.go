package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/middleware"
)

func TestSubmissionHandler_NoAuth(t *testing.T) {
	app := fiber.New()
	app.Use(middleware.Protected())
	NewSubmissionHandler(nil, nil).RegisterRoutes(app.Group("/submissions"))

	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/submissions/8801767f-d7ed-462f-b278-4b2461724c97"},
		{http.MethodPost, "/submissions/send"},
		{http.MethodPost, "/submissions/bulk"},
		{http.MethodPost, "/submissions/expire"},
	} {
		resp, err := app.Test(httptest.NewRequest(r.method, r.path, nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s: %d, want 401", r.method, r.path, resp.StatusCode)
		}
	}
}
