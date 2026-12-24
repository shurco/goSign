package api

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

func settingsApp(caller testutil.FixtureUser) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Use(testutil.AuthMiddleware(caller))
	return app
}

func settingsStatus(t *testing.T, app *fiber.App, method, path, body string) int {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	return resp.StatusCode
}

func TestSettingsRoutes_AdminOnly(t *testing.T) {
	pool := testutil.NewTestDB(t)
	settingQ := queries.NewSettingQueries(pool)
	h := NewSettingsHandler(nil, queries.NewBrandQueries(pool), queries.NewUserQueries(pool), nil, settingQ)

	// Every route of SettingsHandler; the first subtest keeps the list complete.
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/settings/", ""},
		{http.MethodPut, "/settings/email", `{"smtp_host":"evil.example"}`},
		{http.MethodPut, "/settings/sms", `{}`},
		{http.MethodPut, "/settings/storage", `{}`},
		{http.MethodPut, "/settings/geolocation", `{}`},
		{http.MethodDelete, "/settings/geolocation/maxmind-key", ""},
		{http.MethodPost, "/settings/email/test", `{}`},
		{http.MethodPost, "/settings/sms/test", `{}`},
		{http.MethodPost, "/settings/storage/test", `{}`},
		{http.MethodPost, "/settings/geolocation/download", `{}`},
	}

	t.Run("table lists every registered route", func(t *testing.T) {
		app := fiber.New()
		h.RegisterRoutes(app.Group("/settings"))

		registered := make(map[string]bool)
		for _, r := range app.GetRoutes(true) {
			if r.Method != http.MethodHead {
				registered[r.Method+" "+r.Path] = true
			}
		}
		listed := make(map[string]bool)
		for _, r := range routes {
			listed[r.method+" "+r.path] = true
		}
		if !maps.Equal(registered, listed) {
			t.Fatalf("registered = %v, listed = %v",
				slices.Sorted(maps.Keys(registered)), slices.Sorted(maps.Keys(listed)))
		}
	})

	// An API key is refused for its auth type, even under an administrator's user ID.
	asAPIKey := func(c fiber.Ctx) error {
		middleware.GetAuthContext(c).Type = middleware.AuthTypeAPIKey
		return c.Next()
	}
	apiKeyApp := settingsApp(testutil.AdminUser)
	apiKeyApp.Use(asAPIKey)
	callers := map[string]*fiber.App{"regular user": settingsApp(testutil.User1), "api key": apiKeyApp}

	before, err := settingQ.GetGlobalSetting(t.Context(), "smtp")
	if err != nil {
		t.Fatalf("get smtp setting: %v", err)
	}

	for name, app := range callers {
		h.RegisterRoutes(app.Group("/settings"))

		for _, r := range routes {
			t.Run(name+" "+r.method+" "+r.path, func(t *testing.T) {
				if got := settingsStatus(t, app, r.method, r.path, r.body); got != http.StatusForbidden {
					t.Errorf("status = %d, want %d", got, http.StatusForbidden)
				}
			})
		}
	}

	after, err := settingQ.GetGlobalSetting(t.Context(), "smtp")
	if err != nil {
		t.Fatalf("get smtp setting: %v", err)
	}
	if !maps.Equal(before, after) {
		t.Errorf("smtp setting changed: %v, was %v", after, before)
	}

	t.Run("admin gets settings", func(t *testing.T) {
		app := settingsApp(testutil.AdminUser)
		h.RegisterRoutes(app.Group("/settings"))

		if got := settingsStatus(t, app, http.MethodGet, "/settings/", ""); got != http.StatusOK {
			t.Errorf("status = %d, want %d", got, http.StatusOK)
		}
	})

	t.Run("database failure is not reported as forbidden", func(t *testing.T) {
		closed := testutil.NewTestDB(t)
		closed.Close()

		app := settingsApp(testutil.AdminUser)
		NewSettingsHandler(nil, nil, queries.NewUserQueries(closed), nil, nil).RegisterRoutes(app.Group("/settings"))

		if got := settingsStatus(t, app, http.MethodGet, "/settings/", ""); got != http.StatusInternalServerError {
			t.Errorf("status = %d, want %d", got, http.StatusInternalServerError)
		}
	})
}

// The admin check must stay on SettingsHandler routes: other handlers share the
// /settings prefix and serve regular users.
func TestSettingsRoutes_AdminOnlyDoesNotLeak(t *testing.T) {
	pool := testutil.NewTestDB(t)
	userQ := queries.NewUserQueries(pool)
	brandQ := queries.NewBrandQueries(pool)

	app := settingsApp(testutil.User1)
	// Same group and registration order as routes.APIRoutes.
	settings := app.Group("/settings")
	NewSettingsHandler(nil, brandQ, userQ, nil, queries.NewSettingQueries(pool)).RegisterRoutes(settings)
	NewAPIKeyHandler(services.NewAPIKeyService(queries.NewAPIKeyRepository(pool))).RegisterRoutes(settings.Group("/api"))
	NewWebhookHandler(queries.NewWebhookQueries(pool)).RegisterRoutes(settings.Group("/webhooks"))
	NewI18nHandler(userQ, queries.NewOrganizationQueries(pool)).RegisterRoutes(settings.Group("/i18n"))
	NewBrandingHandler(brandQ).RegisterRoutes(settings.Group("/branding"))
	NewEmailTemplateHandler(&queries.EmailTemplateQueries{Pool: pool}, userQ).RegisterRoutes(settings.Group("/email/templates"))

	for _, path := range []string{
		"/settings/api",
		"/settings/webhooks",
		"/settings/i18n/locales",
		"/settings/branding",
		"/settings/email/templates",
	} {
		t.Run(path, func(t *testing.T) {
			if got := settingsStatus(t, app, http.MethodGet, path, ""); got != http.StatusOK {
				t.Errorf("status = %d, want %d", got, http.StatusOK)
			}
		})
	}
}
