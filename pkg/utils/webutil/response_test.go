package webutil

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
)

func TestErrorHandler(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
		wantBody string
	}{
		{"fiber error keeps code and message", fiber.NewError(fiber.StatusForbidden, "no"), http.StatusForbidden, `{"success":false,"message":"no","code":"forbidden"}`},
		{"other error is hidden", errors.New("secret"), http.StatusInternalServerError, `{"success":false,"message":"Internal server error","code":"internal"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
			app.Get("/", func(fiber.Ctx) error { return tt.err })

			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if resp.StatusCode != tt.wantCode {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.wantCode)
			}
			if got := strings.TrimSpace(string(body)); got != tt.wantBody {
				t.Errorf("body = %s, want %s", got, tt.wantBody)
			}
		})
	}
}

// get serves handler once and returns the status and the body of its answer.
func get(t *testing.T, handler fiber.Handler) (int, string) {
	t.Helper()

	app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
	app.Get("/", handler)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, strings.TrimSpace(string(body))
}

func TestErrorHandler_Code(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{"chosen code", NewError(http.StatusConflict, CodeEmailTaken, "taken"), 409, `{"success":false,"message":"taken","code":"email_taken"}`},
		{"wrapped chosen code", fmt.Errorf("signup: %w", NewError(http.StatusConflict, CodeEmailTaken, "taken")), 409, `{"success":false,"message":"taken","code":"email_taken"}`},
		{"chosen code with data", NewErrorData(http.StatusUnprocessableEntity, CodeFieldsInvalid, "bad", fiber.Map{"fields": fiber.Map{"a": "empty"}}), 422, `{"success":false,"message":"bad","code":"fields_invalid","data":{"fields":{"a":"empty"}}}`},
		{"bad request", fiber.ErrBadRequest, 400, `{"success":false,"message":"Bad Request","code":"validation_failed"}`},
		{"unauthorized", fiber.ErrUnauthorized, 401, `{"success":false,"message":"Unauthorized","code":"unauthorized"}`},
		{"forbidden", fiber.ErrForbidden, 403, `{"success":false,"message":"Forbidden","code":"forbidden"}`},
		{"not found", fiber.ErrNotFound, 404, `{"success":false,"message":"Not Found","code":"not_found"}`},
		{"unprocessable", fiber.ErrUnprocessableEntity, 422, `{"success":false,"message":"Unprocessable Entity","code":"validation_failed"}`},
		{"unavailable", fiber.ErrServiceUnavailable, 503, `{"success":false,"message":"Service Unavailable","code":"internal"}`},
		{"unknown error hides the reason", errors.New("password of db is wrong"), 500, `{"success":false,"message":"Internal server error","code":"internal"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := get(t, func(fiber.Ctx) error { return tt.err })
			if status != tt.wantStatus || body != tt.wantBody {
				t.Errorf("got %d %s, want %d %s", status, body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

// The request logger reads the status of a returned error from *fiber.Error.
func TestNewError_IsFiberError(t *testing.T) {
	err := NewError(http.StatusConflict, CodeEmailTaken, "taken")

	fiberErr, ok := errors.AsType[*fiber.Error](err)
	if !ok || fiberErr.Code != http.StatusConflict || err.Error() != "taken" {
		t.Errorf("got %#v, want a *fiber.Error with status 409 and message taken", err)
	}
}

func TestResponse_Code(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		message  string
		data     any
		wantBody string
	}{
		{"error with message", 404, "no template", nil, `{"success":false,"message":"no template","code":"not_found"}`},
		{"error with data", 400, "bad", fiber.Map{"field": "name"}, `{"success":false,"message":"bad","code":"validation_failed","data":{"field":"name"}}`},
		{"success is unchanged", 200, "ok", nil, `{"success":true,"message":"ok"}`},
		{"no message is unchanged", 400, "", fiber.Map{"field": "name"}, `{"field":"name"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := get(t, func(c fiber.Ctx) error { return Response(c, tt.status, tt.message, tt.data) })
			if status != tt.status || body != tt.wantBody {
				t.Errorf("got %d %s, want %d %s", status, body, tt.status, tt.wantBody)
			}
		})
	}
}

// Every 429 says when to try again.
func TestErrorHandler_RetryAfter(t *testing.T) {
	for want, handler := range map[string]fiber.Handler{
		"60":  func(fiber.Ctx) error { return NewError(http.StatusTooManyRequests, CodeRateLimited, "wait") },
		"300": func(fiber.Ctx) error { return NewRetryError(5*time.Minute, CodeTooSoon, "wait") },
		"7": func(c fiber.Ctx) error {
			c.Set(fiber.HeaderRetryAfter, "7")
			return fiber.ErrTooManyRequests
		},
		"": func(fiber.Ctx) error { return fiber.ErrConflict },
	} {
		app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
		app.Get("/", handler)
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if got := resp.Header.Get(fiber.HeaderRetryAfter); got != want {
			t.Errorf("Retry-After = %q, want %q", got, want)
		}
	}
}

func TestNewList_NeverNull(t *testing.T) {
	status, body := get(t, func(c fiber.Ctx) error { return c.JSON(NewList[int](nil, "")) })
	if want := `{"items":[],"next_cursor":""}`; status != http.StatusOK || body != want {
		t.Errorf("got %d %s, want %s", status, body, want)
	}
}
