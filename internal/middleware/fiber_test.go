package middleware

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/pkg/logging"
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

// The token of an invitation and the slug of a signing link are a part of the path.
func TestRequestLogger_HidesSecretPath(t *testing.T) {
	for path, want := range map[string]string{
		"/v1/invitations/s3cret":        "/v1/invitations/***",
		"//v1/invitations//s3cret":      "//v1/invitations//***",
		"/v1/invitations/s3cret/accept": "/v1/invitations/***/accept",
		"/V1/Invitations/s3cret":        "/V1/Invitations/***", // the router ignores the case
		"/invite/s3cret":                "/invite/***",         // the page of the web app, if a proxy sends it here
		"/v1/members/invitations/2":     "/v1/members/invitations/2",
		"/v1/public/sign/s3cret":        "/v1/public/sign/***",
		"/V1/public//sign/s3cret/open":  "/V1/public//sign/***/open",
		"/embed/s3cret/config":          "/embed/***/config",
		"/s/s3cret":                     "/s/***", // the page of the signer
	} {
		var buf bytes.Buffer
		logger := zerolog.New(&buf)
		app := fiber.New()
		app.Use(requestLogger(&logger))

		if _, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil)); err != nil {
			t.Fatalf("app.Test: %v", err)
		}

		if got := buf.String(); strings.Contains(got, "s3cret") || !strings.Contains(got, `"path":"`+want+`"`) {
			t.Errorf("log entry = %s, want the path %s", got, want)
		}
	}
}

// The web app may live on another origin than the API (app.localhost and api.localhost).
func TestFiber_SecurityHeaders(t *testing.T) {
	logger := zerolog.Nop()
	app := fiber.New()
	Fiber(app, &logging.Logger{Logger: &logger}, &config.Config{})

	tests := []struct {
		path      string
		wantCORP  string
		wantCOEP  string
		wantFrame string
	}{
		{"/drive/pages/id/0.jpg", "cross-origin", "require-corp", "SAMEORIGIN"},
		{"/drive/signed/doc.pdf", "cross-origin", "require-corp", "SAMEORIGIN"},
		{"/drive", "cross-origin", "require-corp", "SAMEORIGIN"},
		{"/drivex", "same-origin", "require-corp", "SAMEORIGIN"},
		{"/v1/templates", "same-origin", "require-corp", "SAMEORIGIN"},
		// Customer sites frame /embed, and it frames the signing page of the web app.
		{"/embed/slug", "same-origin", "", ""},
		{"/embedded", "same-origin", "require-corp", "SAMEORIGIN"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			resp, err := app.Test(httptest.NewRequest(http.MethodGet, tt.path, nil))
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			for header, want := range map[string]string{
				"Cross-Origin-Resource-Policy": tt.wantCORP,
				"Cross-Origin-Embedder-Policy": tt.wantCOEP,
				fiber.HeaderXFrameOptions:      tt.wantFrame,
			} {
				if got := resp.Header.Get(header); got != want {
					t.Errorf("%s = %q, want %q", header, got, want)
				}
			}
		})
	}
}

func TestRefuseBrokenText(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Use(refuseBrokenText)
	app.Post("/", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	app.Post("/file", func(c fiber.Ctx) error {
		_, err := c.FormFile("document")
		return err
	})
	send := func(path, contentType, body string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		return resp.StatusCode
	}

	for _, tt := range []struct {
		name, query, body string
		want              int
	}{
		{"nothing", "", "", http.StatusOK},
		{"zero", "", `{"a":"\u0000"}`, http.StatusBadRequest},
		{"zero in a key", "", `{"\u0000":1}`, http.StatusBadRequest},
		{"backslash and letters", "", `{"a":"\\u0000"}`, http.StatusOK},
		{"backslash and zero", "", `{"a":"\\\u0000"}`, http.StatusBadRequest},
		{"letters, then zero", "", `{"a":"\\u0000\u0000"}`, http.StatusBadRequest},
		{"another character", "", `{"a":"\u0001"}`, http.StatusOK},
		{"zero in the query", "?q=a%00", "", http.StatusBadRequest},
		{"percent in the query", "?q=%2500", "", http.StatusOK},
		{"zero in a name of the query", "?a%00=1", "", http.StatusBadRequest},
		{"broken UTF-8 in the query", "?q=%ff", "", http.StatusBadRequest},
		{"letters in the query", "?q=%D1%8F+a", "", http.StatusOK},
	} {
		// The handlers read JSON whatever the client calls it.
		for _, contentType := range []string{"application/json", "multipart/form-data"} {
			if got := send("/"+tt.query, contentType, tt.body); got != tt.want {
				t.Errorf("%s, %s: %d, want %d", tt.name, contentType, got, tt.want)
			}
		}
	}

	const file = "--x\r\nContent-Disposition: form-data; name=\"document\"; filename=\"a.pdf\"\r\n\r\n\\u0000\x00\r\n--x--\r\n"
	if got := send("/file", "multipart/form-data; boundary=x", file); got != http.StatusOK {
		t.Errorf("file in a form: %d, want 200", got)
	}
}

// The check runs before the sign-in and before the limits of requests, so it must not copy an upload.
func TestRefuseBrokenText_UploadNotCopied(t *testing.T) {
	const size = 3 << 20
	var used uint64
	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		err := refuseBrokenText(c)
		runtime.ReadMemStats(&after)
		used = after.TotalAlloc - before.TotalAlloc
		return err
	})
	app.Post("/", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	body := "--x\r\nContent-Disposition: form-data; name=\"document\"; filename=\"a.pdf\"\r\n\r\n" + strings.Repeat("a", size) + "\r\n--x--\r\n"
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != http.StatusOK || used > size/2 {
		t.Errorf("status = %d, memory = %d, want no copy of %d bytes", resp.StatusCode, used, size)
	}
}

func TestRefuseBrokenText_Encoding(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Use(refuseBrokenText)
	app.All("/", func(c fiber.Ctx) error { return c.SendString("file") }) // a download sets no status

	var zipped bytes.Buffer
	w := gzip.NewWriter(&zipped)
	_, _ = w.Write([]byte(`{"a":"\u0000"}`))
	_ = w.Close()

	const zero, form = `{"a":"\u0000"}`, "multipart/form-data; boundary=x"
	for _, tt := range []struct {
		name, method, contentType, encoding, body string
		chunked                                   bool
		want                                      int
	}{
		{"unknown, no body", http.MethodGet, "", "unknown", "", false, http.StatusOK},
		{"unknown, GET with a body", http.MethodGet, "", "unknown", "x", false, http.StatusOK},
		{"unknown, POST without a body", http.MethodPost, "", "unknown", "", false, http.StatusOK},
		{"gzip", http.MethodPost, "application/json", "gzip", zipped.String(), false, http.StatusBadRequest},
		// The server does not parse these as a form, and a handler would read the JSON.
		{"JSON with the type of a form", http.MethodPost, form, "identity", zero, false, http.StatusBadRequest},
		{"JSON with the type of a form, in chunks", http.MethodPost, form, "", zero, true, http.StatusBadRequest},
	} {
		req := httptest.NewRequest(tt.method, "/", strings.NewReader(tt.body))
		if tt.chunked {
			req.TransferEncoding = []string{"chunked"}
		}
		req.Header.Set("Content-Type", tt.contentType)
		if tt.encoding != "" {
			req.Header.Set("Content-Encoding", tt.encoding)
		}
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if resp.StatusCode != tt.want {
			t.Errorf("%s: %d, want %d", tt.name, resp.StatusCode, tt.want)
		}
	}
}
