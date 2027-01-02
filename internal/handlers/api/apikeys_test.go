package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/services"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func TestAPIKeyHandler(t *testing.T) {
	pool := testutil.NewTestDB(t)
	repo := queries.NewAPIKeyRepository(pool)
	service := services.NewAPIKeyService(repo)
	h := NewAPIKeyHandler(service)

	routes := func(app *fiber.App) {
		app.Get("/settings/api", h.List)
		app.Post("/settings/api", h.Create)
		app.Patch("/settings/api/:id", h.Update)
		app.Delete("/settings/api/:id", h.Delete)
	}

	t.Run("list valid user returns 200", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodGet, "/settings/api", nil)
		resp, err := app.Test(req, testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
		}
	})

	t.Run("create invalid json returns 400", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		// name must be string; send number to force JSON binding error.
		body := []byte(`{"name":123}`)
		req := httptest.NewRequest(http.MethodPost, "/settings/api", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req, testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
		}
	})

	t.Run("create then enable disable delete", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		createBody := []byte(`{"name":"mykey"}`)
		createReq := httptest.NewRequest(http.MethodPost, "/settings/api", bytes.NewReader(createBody))
		createReq.Header.Set("Content-Type", "application/json")

		createResp, err := app.Test(createReq, testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("create app.Test: %v", err)
		}
		if createResp.StatusCode != http.StatusCreated {
			t.Fatalf("create status = %d, want %d", createResp.StatusCode, http.StatusCreated)
		}

		var created map[string]any
		if err := json.NewDecoder(createResp.Body).Decode(&created); err != nil {
			t.Fatalf("decode create response: %v", err)
		}
		data, ok := created["data"].(map[string]any)
		if !ok {
			t.Fatalf("created[\"data\"] is not map[string]any: %v", created["data"])
		}
		if _, ok := data["key"].(string); !ok {
			t.Fatalf("data[\"key\"] is not string: %v", data["key"])
		}
		apiKeyMap, ok := data["api_key"].(map[string]any)
		if !ok {
			t.Fatalf("data[\"api_key\"] is not map[string]any: %v", data["api_key"])
		}
		apiKeyID, ok := apiKeyMap["id"].(string)
		if !ok {
			t.Fatalf("api_key[\"id\"] is not string: %v", apiKeyMap["id"])
		}
		patch := func(body string) (*http.Response, error) {
			req := httptest.NewRequest(http.MethodPatch, "/settings/api/"+apiKeyID, bytes.NewReader([]byte(body)))
			req.Header.Set("Content-Type", "application/json")
			return app.Test(req, testutil.WaitForHandler)
		}

		enableResp, err := patch(`{"enabled":true}`)
		if err != nil {
			t.Fatalf("enable app.Test: %v", err)
		}
		if enableResp.StatusCode != http.StatusOK {
			t.Fatalf("enable status = %d, want %d", enableResp.StatusCode, http.StatusOK)
		}

		disableResp, err := patch(`{"enabled":false}`)
		if err != nil {
			t.Fatalf("disable app.Test: %v", err)
		}
		if disableResp.StatusCode != http.StatusOK {
			t.Fatalf("disable status = %d, want %d", disableResp.StatusCode, http.StatusOK)
		}

		missingResp, err := patch(`{}`)
		if err != nil {
			t.Fatalf("missing field app.Test: %v", err)
		}
		if missingResp.StatusCode != http.StatusBadRequest {
			t.Fatalf("missing field status = %d, want %d", missingResp.StatusCode, http.StatusBadRequest)
		}

		deleteResp, err := app.Test(httptest.NewRequest(http.MethodDelete, "/settings/api/"+apiKeyID, nil), testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("delete app.Test: %v", err)
		}
		if deleteResp.StatusCode != http.StatusOK {
			t.Fatalf("delete status = %d, want %d", deleteResp.StatusCode, http.StatusOK)
		}
	})
}

// apiKeyFixture creates an API key owned by User1 and a routed app for the caller.
func apiKeyFixture(t *testing.T, caller testutil.FixtureUser) (*fiber.App, *services.APIKeyService, *models.APIKey) {
	t.Helper()

	service := services.NewAPIKeyService(queries.NewAPIKeyRepository(testutil.NewTestDB(t)))
	_, key, err := service.CreateAPIKey(t.Context(), testutil.User1.OrganizationID, "fixture", authz.RoleAdmin, nil)
	if err != nil {
		t.Fatalf("create api key: %v", err)
	}

	app := settingsApp(caller)
	NewAPIKeyHandler(service).RegisterRoutes(app.Group("/settings/api"))
	return app, service, key
}

func storedAPIKey(t *testing.T, service *services.APIKeyService) *models.APIKey {
	t.Helper()

	keys, err := service.ListKeys(t.Context(), testutil.User1.OrganizationID)
	if err != nil {
		t.Fatalf("list api keys: %v", err)
	}
	if len(keys) != 1 {
		t.Fatalf("api keys = %d, want 1", len(keys))
	}
	return keys[0]
}

func TestAPIKey_ForeignAccount(t *testing.T) {
	app, service, key := apiKeyFixture(t, testutil.User2)

	for _, r := range []struct{ method, body string }{
		{http.MethodPatch, `{"enabled":false}`},
		{http.MethodDelete, ""},
	} {
		if got := settingsStatus(t, app, r.method, "/settings/api/"+key.ID, r.body); got != http.StatusNotFound {
			t.Errorf("%s status = %d, want %d", r.method, got, http.StatusNotFound)
		}
	}

	if !storedAPIKey(t, service).Enabled {
		t.Error("key was disabled by another organization")
	}
}

func TestAPIKey_Toggle(t *testing.T) {
	app, service, key := apiKeyFixture(t, testutil.User1)

	for _, enabled := range []bool{false, true} {
		body := fmt.Sprintf(`{"enabled":%t}`, enabled)
		if got := settingsStatus(t, app, http.MethodPatch, "/settings/api/"+key.ID, body); got != http.StatusOK {
			t.Fatalf("patch %s status = %d, want %d", body, got, http.StatusOK)
		}
		if got := storedAPIKey(t, service).Enabled; got != enabled {
			t.Errorf("enabled = %t, want %t", got, enabled)
		}
	}
}

func TestAPIKey_InvalidID(t *testing.T) {
	app, _, _ := apiKeyFixture(t, testutil.User1)

	// The URN form passes uuid.Parse but PostgreSQL rejects it as is.
	for _, id := range []string{"not-a-uuid", "urn:uuid:11111111-1111-1111-1111-111111111111"} {
		for _, method := range []string{http.MethodPatch, http.MethodDelete} {
			if got := settingsStatus(t, app, method, "/settings/api/"+id, `{"enabled":false}`); got != http.StatusNotFound {
				t.Errorf("%s %s status = %d, want %d", method, id, got, http.StatusNotFound)
			}
		}
	}
}

// protectedStatus sends an X-API-Key request through middleware.Protected.
func protectedStatus(t *testing.T, pool *pgxpool.Pool, apiKey string) int {
	t.Helper()

	middleware.SetAPIKeyValidator(services.NewAPIKeyService(queries.NewAPIKeyRepository(pool)))
	t.Cleanup(func() { middleware.SetAPIKeyValidator(nil) })

	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Get("/", middleware.Protected(), func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-API-Key", apiKey)
	resp, err := app.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	return resp.StatusCode
}

func TestProtected_UnknownAPIKey(t *testing.T) {
	if got := protectedStatus(t, testutil.NewTestDB(t), "nope"); got != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", got, http.StatusUnauthorized)
	}
}

func TestAPIKey_DatabaseFailure(t *testing.T) {
	pool := testutil.NewTestDB(t)
	pool.Close()

	app := settingsApp(testutil.User1)
	NewAPIKeyHandler(services.NewAPIKeyService(queries.NewAPIKeyRepository(pool))).RegisterRoutes(app.Group("/settings/api"))

	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		got := settingsStatus(t, app, method, "/settings/api/11111111-1111-1111-1111-111111111111", `{"enabled":false}`)
		if got != http.StatusInternalServerError {
			t.Errorf("%s status = %d, want %d", method, got, http.StatusInternalServerError)
		}
	}
	if got := protectedStatus(t, pool, "nope"); got != http.StatusInternalServerError {
		t.Errorf("X-API-Key status = %d, want %d", got, http.StatusInternalServerError)
	}
}

func TestAPIKey_ExpiresInThePast(t *testing.T) {
	app, service, _ := apiKeyFixture(t, testutil.User1)

	body := fmt.Sprintf(`{"name":"old","expires_at":%d}`, time.Now().Add(-time.Hour).Unix())
	if got := settingsStatus(t, app, http.MethodPost, "/settings/api", body); got != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", got, http.StatusBadRequest)
	}
	storedAPIKey(t, service) // only the one of the fixture
}

func TestAPIKey_ExpiresAfterYear9999(t *testing.T) {
	app, service, _ := apiKeyFixture(t, testutil.User1)

	body := fmt.Sprintf(`{"name":"far","expires_at":%d}`, time.Date(10000, 2, 1, 0, 0, 0, 0, time.UTC).Unix())
	if got := settingsStatus(t, app, http.MethodPost, "/settings/api", body); got != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", got, http.StatusBadRequest)
	}
	storedAPIKey(t, service) // only the one of the fixture
}
