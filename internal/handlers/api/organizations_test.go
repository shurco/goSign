package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

func TestOrganizationHandler_CRUD(t *testing.T) {
	pool := testutil.NewTestDB(t)
	orgQ := queries.NewOrganizationQueries(pool)
	userQ := queries.NewUserQueries(pool)
	h := NewOrganizationHandler(orgQ, userQ)

	nonExistingOrgID := "11111111-1111-1111-1111-111111111111"

	routes := func(app *fiber.App) {
		app.Post("/company", h.CreateOrganization)
		app.Get("/company", h.GetUserOrganizations)
		app.Get("/company/:organization_id", h.GetOrganization)
		app.Put("/company/:organization_id", h.UpdateOrganization)
		app.Delete("/company/:organization_id", h.DeleteOrganization)
	}

	t.Run("CreateOrganization no auth returns 401", func(t *testing.T) {
		app := fiber.New()
		app.Use(middleware.Protected())
		routes(app)

		req := httptest.NewRequest(http.MethodPost, "/company", bytes.NewReader([]byte(`{}`)))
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

		req := httptest.NewRequest(http.MethodPost, "/company", bytes.NewReader([]byte(`{}`)))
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

		req := httptest.NewRequest(http.MethodPost, "/company", bytes.NewReader([]byte(`{"name":"Test Org"}`)))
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

		getReq := httptest.NewRequest(http.MethodGet, "/company/"+orgID, nil)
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

		req := httptest.NewRequest(http.MethodGet, "/company", nil)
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

		req := httptest.NewRequest(http.MethodGet, "/company", nil)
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

		req := httptest.NewRequest(http.MethodGet, "/company/"+nonExistingOrgID, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
		}
	})

	t.Run("UpdateOrganization not found returns 403", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodPut, "/company/"+nonExistingOrgID, bytes.NewReader([]byte(`{"name":"x"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusForbidden)
		}
	})

	t.Run("DeleteOrganization not found returns 403", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodDelete, "/company/"+nonExistingOrgID, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusForbidden)
		}
	})
}

// Switching gives out a new refresh token, so a stolen access token must not outlive a password reset there.
func TestOrganizationSwitch_EndedSession(t *testing.T) {
	pool := testutil.NewTestDB(t)
	testutil.UseRedis(t)
	orgQ := queries.NewOrganizationQueries(pool)
	h := NewOrganizationHandler(orgQ, queries.NewUserQueries(pool))
	admin := testutil.AdminUser
	org := &models.Organization{ID: uuid.NewString(), Name: "Switch Org", OwnerID: admin.AccountID}
	if err := orgQ.CreateOrganization(t.Context(), org); err != nil {
		t.Fatalf("create organization: %v", err)
	}
	member := &models.OrganizationMember{ID: uuid.NewString(), OrganizationID: org.ID, UserID: admin.AccountID, Role: models.OrganizationRoleOwner}
	if err := orgQ.AddOrganizationMember(t.Context(), member); err != nil {
		t.Fatalf("add member: %v", err)
	}
	token, err := middleware.CreateTokenWithOrg(&models.User{ID: admin.ID, AccountID: admin.AccountID}, "")
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	h.RegisterRoutes(app.Group("/company", middleware.Protected()))

	assertStatus := func(want int) {
		t.Helper()
		for _, path := range []string{"/company/switch", "/company/" + org.ID + "/switch"} {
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
	if err := services.EndUserSessions(admin.ID); err != nil {
		t.Fatalf("end sessions: %v", err)
	}
	assertStatus(http.StatusUnauthorized)
}
