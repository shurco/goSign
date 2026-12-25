package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// useDB makes the database the one that middleware reads the membership from.
func useDB(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	prev := queries.DB
	queries.New(pool)
	t.Cleanup(func() { queries.DB = prev })
}

func TestOrganizationHandler_CRUD(t *testing.T) {
	pool := testutil.NewTestDB(t)
	orgQ := queries.NewOrganizationQueries(pool)
	h := NewOrganizationHandler(orgQ, queries.NewUserQueries(pool))

	nonExistingOrgID := "11111111-1111-1111-1111-111111111111"

	useDB(t, pool)
	routes := func(app *fiber.App) {
		h.RegisterRoutes(app.Group("/organizations"))
	}

	t.Run("CreateOrganization no auth returns 401", func(t *testing.T) {
		app := fiber.New()
		app.Use(middleware.Protected())
		routes(app)

		req := httptest.NewRequest(http.MethodPost, "/organizations", bytes.NewReader([]byte(`{}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
		}
	})

	t.Run("CreateOrganization missing name returns 400", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodPost, "/organizations", bytes.NewReader([]byte(`{}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
		}
	})

	t.Run("CreateOrganization valid then GetOrganization returns 200", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodPost, "/organizations", bytes.NewReader([]byte(`{"name":"Test Org"}`)))
		req.Header.Set("Content-Type", "application/json")
		createResp, err := app.Test(req)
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
		org, ok := data["organization"].(map[string]any)
		if !ok {
			t.Fatalf("data[\"organization\"] is not map[string]any: %v", data["organization"])
		}
		orgID, ok := org["id"].(string)
		if !ok {
			t.Fatalf("org[\"id\"] is not string: %v", org["id"])
		}

		// The answer is only for the current organization.
		user := testutil.User1
		user.OrganizationID = orgID
		app = fiber.New()
		app.Use(testutil.AuthMiddleware(user))
		routes(app)

		getReq := httptest.NewRequest(http.MethodGet, "/organizations/"+orgID, nil)
		getResp, err := app.Test(getReq)
		if err != nil {
			t.Fatalf("get app.Test: %v", err)
		}
		if getResp.StatusCode != http.StatusOK {
			t.Fatalf("get status = %d, want %d", getResp.StatusCode, http.StatusOK)
		}
	})

	t.Run("GetUserOrganizations no auth returns 401", func(t *testing.T) {
		app := fiber.New()
		app.Use(middleware.Protected())
		routes(app)

		req := httptest.NewRequest(http.MethodGet, "/organizations", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
		}
	})

	t.Run("GetUserOrganizations valid returns 200", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodGet, "/organizations", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
		}
	})

	t.Run("GetOrganization not found returns 404", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodGet, "/organizations/"+nonExistingOrgID, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
		}
	})

	t.Run("UpdateOrganization not found returns 404", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodPut, "/organizations/"+nonExistingOrgID, bytes.NewReader([]byte(`{"name":"x"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
		}
	})

	t.Run("DeleteOrganization not found returns 404", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodDelete, "/organizations/"+nonExistingOrgID, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
		}
	})
}

// Switching gives out a new refresh token, so a stolen access token must not outlive a password reset there.
func TestOrganizationSwitch_EndedSession(t *testing.T) {
	pool := testutil.NewTestDB(t)
	testutil.UseRedis(t)
	useDB(t, pool)
	orgQ := queries.NewOrganizationQueries(pool)
	h := NewOrganizationHandler(orgQ, queries.NewUserQueries(pool))
	admin := testutil.AdminUser
	org := &models.Organization{ID: uuid.NewString(), Name: "Switch Org"}
	if err := orgQ.CreateOrganization(t.Context(), org, admin.ID); err != nil {
		t.Fatalf("create organization: %v", err)
	}
	token, _, err := middleware.NewToken(middleware.TokenAccess, admin.ID, admin.OrganizationID, 1)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	h.RegisterRoutes(app.Group("/organizations", middleware.Protected()))

	assertStatus := func(want int) {
		t.Helper()
		for _, path := range []string{"/organizations/" + admin.OrganizationID + "/switch", "/organizations/" + org.ID + "/switch"} {
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			if resp.StatusCode != want {
				t.Errorf("POST %s: status = %d, want %d", path, resp.StatusCode, want)
			}
		}
	}

	assertStatus(http.StatusOK)
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET session_version = session_version + 1 WHERE id = $1`, admin.ID); err != nil {
		t.Fatalf("end sessions: %v", err)
	}
	assertStatus(http.StatusUnauthorized)
}
