package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

// The middleware refuses a missing user, so only one who is deleted in between gets here.
func TestUserHandler_UnknownUser(t *testing.T) {
	h := NewUserHandler(queries.NewUserQueries(testutil.NewTestDB(t)), nil)
	app := fiber.New()
	app.Use(testutil.AuthMiddleware(testutil.FixtureUser{ID: "00000000-0000-0000-0000-000000000000"}))
	app.Get("/users/me", h.GetCurrentUser)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/users/me", nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
}
