package handlers

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/testutil"
)

func setupTestApp() *fiber.App {
	app := fiber.New()
	return app
}

func TestRefreshTokenEndpoint(t *testing.T) {
	useTestDB(t)
	testutil.UseRedis(t)

	refreshToken := signInAs(t, testutil.User1.Email, "user123")
	status, body, next := refreshWith(t, refreshToken)

	if status != http.StatusOK || next == "" || next == refreshToken {
		t.Fatalf("refresh: %d %s, cookie %q, want a new one", status, body, next)
	}
	if !strings.Contains(body, "access_token") || strings.Contains(body, "refresh_token") {
		t.Errorf("answer = %s, want the access token only", body)
	}
}

func TestRefreshTokenEndpointInvalidToken(t *testing.T) {
	for name, cookie := range map[string]string{"no cookie": "", "invalid refresh token": "invalid-token"} {
		t.Run(name, func(t *testing.T) {
			if status, body, _ := sendWithCookie(t, RefreshToken, "", cookie); status != http.StatusUnauthorized {
				t.Errorf("%d %s, want 401", status, body)
			}
		})
	}
}
