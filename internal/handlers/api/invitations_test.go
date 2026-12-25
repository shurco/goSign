package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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

	invitation := &models.OrganizationInvitation{
		Email:       testutil.User2.Email,
		Role:        models.OrganizationRoleMember,
		ExpiresAt:   time.Now().Add(time.Hour),
		InvitedByID: testutil.User1.ID,
	}
	if err := orgQ.CreateOrganizationInvitation(ctx, orgID, invitation, func(queries.Querier) error { return nil }); err != nil {
		t.Fatalf("CreateOrganizationInvitation: %v", err)
	}
	link, err := orgQ.RenewInvitationToken(ctx, invitation.ID)
	if err != nil {
		t.Fatalf("RenewInvitationToken: %v", err)
	}
	token := link.Token

	setupInvRoutes := func(app *fiber.App) {
		invH.RegisterRoutes(app.Group("/invitations"))
	}

	t.Run("AcceptInvitation no auth returns 401", func(t *testing.T) {
		app := fiber.New()
		setupInvRoutes(app)

		req := httptest.NewRequest(http.MethodPost, "/invitations/accept", strings.NewReader(`{"token":"`+token+`"}`))
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
		}
	})

	t.Run("AcceptInvitation without a token returns 400", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		setupInvRoutes(app)

		req := httptest.NewRequest(http.MethodPost, "/invitations/accept", strings.NewReader(`{}`))
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
		}
	})

	t.Run("AcceptInvitation non-existing token returns 404", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		setupInvRoutes(app)

		req := httptest.NewRequest(http.MethodPost, "/invitations/accept", strings.NewReader(`{"token":"invalid-token"}`))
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

		req := httptest.NewRequest(http.MethodPost, "/invitations/preview", strings.NewReader(`{"token":"bad-token"}`))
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

		req := httptest.NewRequest(http.MethodPost, "/invitations/preview", strings.NewReader(`{"token":"`+token+`"}`))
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

		req := httptest.NewRequest(http.MethodPost, "/invitations/accept", strings.NewReader(`{"token":"`+token+`"}`))
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
		}
	})
}
