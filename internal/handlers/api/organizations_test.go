package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// useDB makes the database the one that middleware reads the membership from.
func useDB(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	prev := queries.DB
	queries.New(pool)
	t.Cleanup(func() { queries.DB = prev })
}

// Switching gives out a new access token, so a token of a closed session must not get one.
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
	token, _, err := middleware.NewToken(middleware.TokenAccess, admin.ID, admin.OrganizationID, admin.ID) // the session of the test database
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
			resp, err := app.Test(req, testutil.WaitForHandler)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			if resp.StatusCode != want {
				t.Errorf("POST %s: status = %d, want %d", path, resp.StatusCode, want)
			}
		}
	}

	assertStatus(http.StatusOK)
	if _, err := pool.Exec(t.Context(), `UPDATE session SET revoked_at = now() WHERE user_id = $1`, admin.ID); err != nil {
		t.Fatalf("end sessions: %v", err)
	}
	assertStatus(http.StatusUnauthorized)
}
