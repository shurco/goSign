package webutil

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestUUIDParam(t *testing.T) {
	const id = "f81d4fae-7dec-11d0-a765-00a0c91e6bf6"

	tests := []struct {
		name       string
		param      string
		wantStatus int
		wantID     string
	}{
		{"uuid", id, http.StatusOK, id},
		{"upper case", "F81D4FAE-7DEC-11D0-A765-00A0C91E6BF6", http.StatusOK, id},
		// PostgreSQL does not read this form, so the helper returns the canonical one.
		{"urn form", "urn:uuid:" + id, http.StatusOK, id},
		{"word", "abc", http.StatusNotFound, ""},
		{"too long", id + "0", http.StatusNotFound, ""},
		{"sql", "1'%20OR%20'1", http.StatusNotFound, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
			app.Get("/:id", func(c fiber.Ctx) error {
				var err error
				got, err = UUIDParam(c, "id")
				return err
			})

			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/"+tt.param, nil))
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			if resp.StatusCode != tt.wantStatus || got != tt.wantID {
				t.Errorf("got %d %q, want %d %q", resp.StatusCode, got, tt.wantStatus, tt.wantID)
			}
		})
	}
}
