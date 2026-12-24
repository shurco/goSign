package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog"

	"github.com/shurco/gosign/pkg/utils/webutil"
)

func TestRequestLogger_StatusAndLevel(t *testing.T) {
	tests := []struct {
		name       string
		handler    fiber.Handler
		wantStatus int
		wantLevel  string
		wantError  string
	}{
		{
			name:       "4xx fiber error",
			handler:    func(fiber.Ctx) error { return fiber.NewError(fiber.StatusForbidden, "not yours") },
			wantStatus: http.StatusForbidden,
			wantLevel:  "info",
			wantError:  "not yours",
		},
		{
			name:       "plain error",
			handler:    func(fiber.Ctx) error { return errors.New("boom") },
			wantStatus: http.StatusInternalServerError,
			wantLevel:  "error",
			wantError:  "boom",
		},
		{
			name:       "success",
			handler:    func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) },
			wantStatus: http.StatusOK,
			wantLevel:  "info",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := zerolog.New(&buf)
			app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
			app.Use(requestLogger(&logger))
			app.Get("/", tt.handler)

			if _, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil)); err != nil {
				t.Fatalf("app.Test: %v", err)
			}

			var entry struct {
				Level  string `json:"level"`
				Status int    `json:"status"`
				Error  string `json:"error"`
			}
			if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
				t.Fatalf("decode log entry %q: %v", buf.String(), err)
			}
			if entry.Status != tt.wantStatus || entry.Level != tt.wantLevel || entry.Error != tt.wantError {
				t.Errorf("entry = %+v, want status %d, level %q, error %q", entry, tt.wantStatus, tt.wantLevel, tt.wantError)
			}
		})
	}
}

// Email verification links and OAuth callbacks carry secrets in the query string.
func TestRequestLogger_OmitsQuery(t *testing.T) {
	var buf bytes.Buffer
	logger := zerolog.New(&buf)
	app := fiber.New()
	app.Use(requestLogger(&logger))
	app.Get("/auth/verify-email", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	if _, err := app.Test(httptest.NewRequest(http.MethodGet, "/auth/verify-email?token=s3cret", nil)); err != nil {
		t.Fatalf("app.Test: %v", err)
	}

	if got := buf.String(); strings.Contains(got, "s3cret") || !strings.Contains(got, `"path":"/auth/verify-email"`) {
		t.Errorf("log entry = %s, want the path without the token", got)
	}
}
