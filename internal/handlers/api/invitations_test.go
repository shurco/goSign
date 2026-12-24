package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

func TestInvitationHandler(t *testing.T) {
	pool := testutil.NewTestDB(t)
	orgQ := queries.NewOrganizationQueries(pool)

	invH := NewInvitationHandler(orgQ)

	ctx := context.Background()

	orgID := uuid.New().String()
	org := &models.Organization{ID: orgID, Name: "Test Org"}
	if err := orgQ.CreateOrganization(ctx, org, testutil.User1.ID); err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}

	// The database keeps only a hash of the token, so the test makes its own.
	token := uuid.NewString()
	invitation := &models.OrganizationInvitation{
		ID:             uuid.NewString(),
		OrganizationID: orgID,
		Email:          testutil.User2.Email,
		Role:           models.OrganizationRoleMember,
		Token:          token,
		ExpiresAt:      time.Now().Add(time.Hour),
		InvitedByID:    testutil.User1.ID,
	}
	if err := orgQ.CreateOrganizationInvitation(ctx, invitation); err != nil {
		t.Fatalf("CreateOrganizationInvitation: %v", err)
	}

	setupInvRoutes := func(app *fiber.App) {
		invH.RegisterRoutes(app.Group("/invitations"))
	}

	t.Run("AcceptInvitation no auth returns 401", func(t *testing.T) {
		app := fiber.New()
		setupInvRoutes(app)

		req := httptest.NewRequest(http.MethodPost, "/invitations/"+token+"/accept", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
		}
	})

	t.Run("AcceptInvitation empty token path returns 404 (route not matched)", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		setupInvRoutes(app)

		// Some routers capture empty segments as empty param; try the documented plan path style.
		req := httptest.NewRequest(http.MethodPost, "/invitations//accept", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
		}
	})

	t.Run("AcceptInvitation non-existing token returns 404", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		setupInvRoutes(app)

		req := httptest.NewRequest(http.MethodPost, "/invitations/invalid-token/accept", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
		}
	})

	t.Run("GetInvitationDetails non-existing token returns 404", func(t *testing.T) {
		app := fiber.New()
		setupInvRoutes(app)

		req := httptest.NewRequest(http.MethodGet, "/invitations/bad-token", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
		}
	})

	t.Run("GetInvitationDetails valid token returns 200", func(t *testing.T) {
		app := fiber.New()
		// Even though this endpoint doesn't require user_id, keep auth to match the request pattern.
		app.Use(testutil.AuthMiddleware(testutil.User1))
		setupInvRoutes(app)

		req := httptest.NewRequest(http.MethodGet, "/invitations/"+token, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
		}
	})

	t.Run("AcceptInvitation invalid auth header still returns 401 via middleware.Protected", func(t *testing.T) {
		// This is a sanity check for auth-guard behavior in tests.
		app := fiber.New()
		app.Use(middleware.Protected())
		setupInvRoutes(app)

		req := httptest.NewRequest(http.MethodPost, "/invitations/"+token+"/accept", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
		}
	})
}
