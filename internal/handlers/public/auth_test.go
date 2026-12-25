package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/testutil"
)

func setupTestApp() *fiber.App {
	app := fiber.New()
	return app
}

func TestRefreshTokenEndpoint(t *testing.T) {
	useTestDB(t)
	testutil.UseRedis(t)

	app := setupTestApp()
	app.Post("/auth/refresh", RefreshToken)

	refreshToken := signInAs(t, testutil.User1.Email, "user123")

	// Test refresh endpoint
	reqBody := map[string]string{
		"refresh_token": refreshToken,
	}
	bodyBytes, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test() failed: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Errorf("RefreshToken endpoint status = %v, want %v", resp.StatusCode, http.StatusOK)
	}

	// Parse response
	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	// Check that new tokens were returned
	data, ok := result["data"].(map[string]any)
	if !ok {
		t.Fatal("Response data is not a map")
	}

	if _, ok := data["access_token"]; !ok {
		t.Error("Response missing access_token")
	}

	if _, ok := data["refresh_token"]; !ok {
		t.Error("Response missing refresh_token")
	}
}

func TestRefreshTokenEndpointInvalidToken(t *testing.T) {
	app := setupTestApp()
	app.Post("/auth/refresh", RefreshToken)

	tests := []struct {
		name           string
		refreshToken   string
		wantStatusCode int
	}{
		{
			name:           "empty refresh token",
			refreshToken:   "",
			wantStatusCode: http.StatusBadRequest,
		},
		{
			name:           "invalid refresh token",
			refreshToken:   "invalid-token",
			wantStatusCode: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqBody := map[string]string{
				"refresh_token": tt.refreshToken,
			}
			bodyBytes, _ := json.Marshal(reqBody)

			req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")

			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test() failed: %v", err)
			}

			if resp.StatusCode != tt.wantStatusCode {
				t.Errorf("RefreshToken endpoint status = %v, want %v", resp.StatusCode, tt.wantStatusCode)
			}
		})
	}
}
