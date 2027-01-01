package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func settingsApp(caller testutil.FixtureUser) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Use(testutil.AuthMiddleware(caller))
	return app
}

func settingsStatus(t *testing.T, app *fiber.App, method, path, body string) int {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	return resp.StatusCode
}

func TestSettingsHandler_Validation(t *testing.T) {
	h := NewSettingsHandler(nil, nil, nil)

	tests := []struct {
		name         string
		setupApp     func() *fiber.App
		method       string
		path         string
		body         string
		expectedCode int
	}{
		{
			name: "update email invalid json returns 400",
			setupApp: func() *fiber.App {
				app := fiber.New()
				app.Use(testutil.AuthMiddleware(testutil.User1))
				app.Put("/settings/email", h.UpdateEmail)
				return app
			},
			method:       http.MethodPut,
			path:         "/settings/email",
			body:         `{"provider":123}`,
			expectedCode: http.StatusBadRequest,
		},
		{
			name: "update email nil setting queries returns 500",
			setupApp: func() *fiber.App {
				app := fiber.New()
				app.Use(testutil.AuthMiddleware(testutil.User1))
				app.Put("/settings/email", h.UpdateEmail)
				return app
			},
			method:       http.MethodPut,
			path:         "/settings/email",
			body:         `{"provider":"smtp","smtp_host":"smtp.local","smtp_port":"1025","smtp_user":"u"}`,
			expectedCode: http.StatusInternalServerError,
		},
		{
			name: "test sms missing to_phone returns 400",
			setupApp: func() *fiber.App {
				app := fiber.New()
				app.Use(testutil.AuthMiddleware(testutil.User1))
				app.Post("/settings/sms/test", h.TestSMS)
				return app
			},
			method:       http.MethodPost,
			path:         "/settings/sms/test",
			body:         `{}`,
			expectedCode: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := tc.setupApp()
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}

			resp, err := app.Test(req, testutil.WaitForHandler)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			if resp.StatusCode != tc.expectedCode {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.expectedCode)
			}
		})
	}
}
