package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/storage/redis"
)

// The access token may have expired by the time the user signs out, so the refresh token is enough.
func TestSignOut_NeedsNoAccessToken(t *testing.T) {
	stub := testutil.UseRedis(t)
	for _, token := range []string{"mine", "other"} {
		if err := stub.Set("refresh_token:"+token, "user", time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	app := fiber.New()
	APIRoutes(app, &APIHandlers{})

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/signout", strings.NewReader(`{"refresh_token":"mine"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if redis.Conn.Get("refresh_token:mine").Err() == nil {
		t.Error("the refresh token was not revoked")
	}
	if err := redis.Conn.Get("refresh_token:other").Err(); err != nil {
		t.Errorf("another session was revoked: %v", err)
	}
}
