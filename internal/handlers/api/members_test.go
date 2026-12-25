package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

type stubMailer struct{}

func (stubMailer) Ready() bool                         { return true }
func (stubMailer) SendInvitation(_, _, _ string) error { return nil }

func TestMemberHandler_OrganizationMembersAndInvite(t *testing.T) {
	pool := testutil.NewTestDB(t)
	orgQ := queries.NewOrganizationQueries(pool)
	h := NewMemberHandler(orgQ, stubMailer{})
	useDB(t, pool)

	ctx := context.Background()

	orgID := uuid.New().String()
	org := &models.Organization{ID: orgID, Name: "Test Org"}
	if err := orgQ.CreateOrganization(ctx, org, testutil.User1.ID); err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}

	user := testutil.User1
	user.OrganizationID = orgID
	appRoute := func(app *fiber.App) {
		h.RegisterRoutes(app.Group("/members"))
	}

	t.Run("no auth GetOrganizationMembers returns 401", func(t *testing.T) {
		app := fiber.New()
		app.Use(middleware.Protected())
		appRoute(app)

		req := httptest.NewRequest(http.MethodGet, "/members", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
		}
	})

	t.Run("InviteMember missing email returns 400", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(user))
		appRoute(app)

		req := httptest.NewRequest(
			http.MethodPost,
			"/members/invitations",
			bytes.NewReader([]byte(`{}`)),
		)
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
		}
	})

	t.Run("InviteMember valid returns 201", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(user))
		appRoute(app)

		req := httptest.NewRequest(
			http.MethodPost,
			"/members/invitations",
			bytes.NewReader([]byte(`{"email":"x@x.com","role":"member"}`)),
		)
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusCreated)
		}
	})
}
