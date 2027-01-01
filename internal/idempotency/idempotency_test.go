package idempotency_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/idempotency"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// newApp has one route with the middleware. answer is what its handler does.
func newApp(t *testing.T, answer fiber.Handler) *fiber.App {
	t.Helper()

	pool := testutil.NewTestDB(t)
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Post("/things", testutil.AuthMiddleware(testutil.User1), idempotency.Handler(pool), answer)
	app.Post("/things/:id/copy", testutil.AuthMiddleware(testutil.User1), idempotency.Handler(pool), answer)
	return app
}

func send(t *testing.T, app *fiber.App, key, contentType string, body []byte) (int, string) {
	t.Helper()
	return sendTo(t, app, "/things", key, contentType, body)
}

func sendTo(t *testing.T, app *fiber.App, path, key, contentType string, body []byte) (int, string) {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set(idempotency.Header, key)
	resp, err := app.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(raw)
}

func form(t *testing.T, boundary, name, file string) (string, []byte) {
	t.Helper()

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.SetBoundary(boundary); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteField("name", name); err != nil {
		t.Fatal(err)
	}
	part, err := w.CreateFormFile("file", "lease.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, file); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return w.FormDataContentType(), body.Bytes()
}

// A client makes a new boundary for a repeated form.
func TestIdempotency_MultipartBoundary(t *testing.T) {
	calls := 0
	app := newApp(t, func(c fiber.Ctx) error {
		calls++
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": idempotency.ResourceID(c)})
	})
	request := func(boundary, name, file string) (int, string) {
		contentType, body := form(t, boundary, name, file)
		return send(t, app, "form", contentType, body)
	}

	status, first := request("boundary-one", "Lease", "%PDF-1")
	again, second := request("boundary-two", "Lease", "%PDF-1")

	if status != http.StatusCreated || again != status || second != first || calls != 1 {
		t.Errorf("replay: %d %s, then %d %s, %d calls, want the same answer and one call", status, first, again, second, calls)
	}
	for what, got := range map[string]func() (int, string){
		"another field": func() (int, string) { return request("boundary-one", "Loan", "%PDF-1") },
		"another file":  func() (int, string) { return request("boundary-one", "Lease", "%PDF-2") },
	} {
		if status, body := got(); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", what, status, body)
		}
	}
}

// An error of the server is not the answer to the request: the next try runs again, with the same id.
func TestIdempotency_ServerErrorNotStored(t *testing.T) {
	var ids []string
	app := newApp(t, func(c fiber.Ctx) error {
		ids = append(ids, idempotency.ResourceID(c))
		switch len(ids) {
		case 1:
			return io.ErrUnexpectedEOF
		case 2:
			return c.SendStatus(fiber.StatusServiceUnavailable)
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": idempotency.ResourceID(c)})
	})

	for i, want := range []int{http.StatusInternalServerError, http.StatusServiceUnavailable, http.StatusCreated, http.StatusCreated} {
		if status, body := send(t, app, "retry", "application/json", []byte(`{}`)); status != want {
			t.Errorf("try %d: %d %s, want %d", i+1, status, body, want)
		}
	}
	if len(ids) != 3 || ids[0] == "" || ids[0] != ids[1] || ids[1] != ids[2] {
		t.Errorf("ids of the calls = %q, want one id three times", ids)
	}
}

// Without the header nothing is kept.
func TestIdempotency_NoKey(t *testing.T) {
	calls := 0
	app := newApp(t, func(c fiber.Ctx) error {
		calls++
		if id := idempotency.ResourceID(c); id != "" {
			t.Errorf("ResourceID = %q, want none", id)
		}
		return c.SendStatus(fiber.StatusCreated)
	})

	for range 2 {
		send(t, app, "", "application/json", []byte(`{}`))
	}
	if calls != 2 {
		t.Errorf("%d calls, want 2", calls)
	}
}

// The same key and body for another object of the same route is another request.
func TestIdempotency_RouteParameter(t *testing.T) {
	app := newApp(t, func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusCreated) })

	first, body := sendTo(t, app, "/things/a/copy", "copy", "application/json", []byte(`{}`))
	other, otherBody := sendTo(t, app, "/things/b/copy", "copy", "application/json", []byte(`{}`))

	if first != http.StatusCreated || other != http.StatusUnprocessableEntity {
		t.Errorf("a: %d %s, then b: %d %s, want 201 and 422", first, body, other, otherBody)
	}
}
