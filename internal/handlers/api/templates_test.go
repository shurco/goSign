package api

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/pdfimport"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// A client learns when to try again, whether the wait or the time for the request has ended.
func TestImportFailure_Busy(t *testing.T) {
	for _, err := range []error{pdfimport.ErrBusy, fmt.Errorf("store: %w", context.DeadlineExceeded)} {
		app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
		app.Get("/", func(c fiber.Ctx) error { return importFailure(c, err) })
		response, testErr := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
		if testErr != nil {
			t.Fatal(testErr)
		}
		if after := response.Header.Get("Retry-After"); response.StatusCode != http.StatusServiceUnavailable || after != "60" {
			t.Errorf("%v: %d, Retry-After %q, want 503 and 60", err, response.StatusCode, after)
		}
	}
}

func TestTemplateHandler_Validation(t *testing.T) {
	h := NewTemplateHandler(nil, nil, nil)

	tests := []struct {
		name         string
		setupApp     func() *fiber.App
		method       string
		path         string
		body         string
		expectedCode int
	}{
		{
			name: "create invalid json returns 400",
			setupApp: func() *fiber.App {
				app := fiber.New()
				app.Use(testutil.AuthMiddleware(testutil.User1))
				app.Post("/templates", h.Create)
				return app
			},
			method:       http.MethodPost,
			path:         "/templates",
			body:         `{"name":123}`,
			expectedCode: http.StatusBadRequest,
		},
		{
			name: "create missing name returns 400",
			setupApp: func() *fiber.App {
				app := fiber.New()
				app.Use(testutil.AuthMiddleware(testutil.User1))
				app.Post("/templates", h.Create)
				return app
			},
			method:       http.MethodPost,
			path:         "/templates",
			body:         `{}`,
			expectedCode: http.StatusBadRequest,
		},
		{
			name: "create from file missing file returns 400",
			setupApp: func() *fiber.App {
				app := fiber.New()
				app.Use(testutil.AuthMiddleware(testutil.User1))
				app.Post("/templates/from-file", h.CreateFromType)
				return app
			},
			method:       http.MethodPost,
			path:         "/templates/from-file",
			body:         `{"name":"Doc","type":"pdf"}`,
			expectedCode: http.StatusBadRequest,
		},
		{
			name: "add to favorites invalid json returns 400",
			setupApp: func() *fiber.App {
				app := fiber.New()
				app.Use(testutil.AuthMiddleware(testutil.User1))
				app.Post("/templates/favorites", h.AddToFavorites)
				return app
			},
			method:       http.MethodPost,
			path:         "/templates/favorites",
			body:         `{"template_id":123}`,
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
