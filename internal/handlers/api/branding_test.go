package api

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

func TestBrandingHandler(t *testing.T) {
	h := NewBrandingHandler(nil)

	t.Run("GetBranding no auth returns 401", func(t *testing.T) {
		app := fiber.New()
		app.Use(middleware.Protected())
		app.Get("/settings/branding", h.GetBranding)

		req := httptest.NewRequest(http.MethodGet, "/settings/branding", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
		}
	})

	t.Run("GetBranding nil queries returns 500", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		app.Get("/settings/branding", h.GetBranding)

		req := httptest.NewRequest(http.MethodGet, "/settings/branding", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusInternalServerError)
		}
	})

	t.Run("UpdateBranding invalid body returns 400", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		app.Put("/settings/branding", h.UpdateBranding)

		req := httptest.NewRequest(http.MethodPut, "/settings/branding", bytes.NewReader([]byte(`{"branding":"bad"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
		}
	})
}

// Both the branding page and the settings of the server show the saved branding.
func TestBranding_SavedAndShown(t *testing.T) {
	pool := testutil.NewTestDB(t)
	brandQ := queries.NewBrandQueries(pool)
	app := settingsApp(testutil.AdminUser)
	settings := app.Group("/settings")
	NewSettingsHandler(nil, brandQ, queries.NewUserQueries(pool), nil, queries.NewSettingQueries(pool)).RegisterRoutes(settings)
	NewBrandingHandler(brandQ).RegisterRoutes(settings.Group("/branding"))

	for _, body := range []string{`{"branding":{"company_name":"Acme"}}`, `{"branding":{"logo_url":"logo.png"}}`} {
		if got := settingsStatus(t, app, http.MethodPut, "/settings/branding", body); got != http.StatusOK {
			t.Fatalf("PUT %s: status = %d, want %d", body, got, http.StatusOK)
		}
	}

	for _, path := range []string{"/settings/branding", "/settings/"} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if !strings.Contains(string(body), `"company_name":"Acme"`) || !strings.Contains(string(body), `"logo_url":"logo.png"`) {
			t.Errorf("GET %s = %s, want the saved branding", path, body)
		}
	}
}
