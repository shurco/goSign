package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/testutil"
)

func TestI18nHandler_GetLocales(t *testing.T) {
	app := fiber.New()
	app.Use(testutil.AuthMiddleware(testutil.User1))
	app.Get("/settings/i18n/locales", NewI18nHandler().GetLocales)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/settings/i18n/locales", nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	data := body["data"].(map[string]any)
	uiLocales := data["ui_locales"].(map[string]any)
	if got, want := len(uiLocales), 7; got != want {
		t.Fatalf("ui_locales count = %d, want %d", got, want)
	}
}
