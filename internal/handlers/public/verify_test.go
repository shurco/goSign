package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// noDatabase is a handler whose database does not answer: a request that comes to it is one that was
// let in.
func noDatabase(t *testing.T) *VerifyHandler {
	t.Helper()

	pool, err := pgxpool.New(t.Context(), "postgres://nobody@127.0.0.1:1/none")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return NewVerifyHandler(nil, &queries.TrustQueries{Pool: pool}, nil, nil, make(chan struct{}, 1))
}

// sendPDF sends a file of this size and returns the status, the code of the answer and Retry-After.
func sendPDF(t *testing.T, h *VerifyHandler, size int) (int, string, string) {
	t.Helper()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("document", "a.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(make([]byte, size)); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler, BodyLimit: 51 << 20})
	app.Post("/", h.PDF)
	request := httptest.NewRequest(http.MethodPost, "/", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := app.Test(request, testutil.WaitForHandler)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	var answer webutil.HTTPResponse
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, answer.Code, response.Header.Get(fiber.HeaderRetryAfter)
}

// A file waits for nothing: with all places taken it is refused before it is read.
func TestVerifyPDF_Busy(t *testing.T) {
	h := noDatabase(t)
	for range cap(h.places) {
		h.places <- struct{}{}
	}

	if status, code, after := sendPDF(t, h, 1); status != http.StatusTooManyRequests || code != webutil.CodeRateLimited || after != "60" {
		t.Errorf("all places taken: %d %s, Retry-After %q, want 429", status, code, after)
	}
	// The size is checked first: such a file does not have to come again.
	if status, code, _ := sendPDF(t, h, int(engine.Defaults.MaxBytes)+1); status != http.StatusRequestEntityTooLarge || code != webutil.CodePDFTooLarge {
		t.Errorf("too large: %d %s, want 413", status, code)
	}
}

func TestVerifyPDF_PlaceIsFreed(t *testing.T) {
	h := noDatabase(t)

	for range cap(h.places) + 1 {
		if status, code, _ := sendPDF(t, h, 1); status != http.StatusInternalServerError {
			t.Fatalf("without a database: %d %s, want 500", status, code)
		}
	}
	if taken := len(h.places); taken != 0 {
		t.Errorf("%d places are still taken", taken)
	}
}

// One client cannot take the places of all others: its second file is refused while the first one is here.
func TestVerifyPDF_OneOfAClient(t *testing.T) {
	h := noDatabase(t)
	leave, ok := h.clients.enter("0.0.0.0/32") // the address of app.Test
	if !ok {
		t.Fatal("the first file is refused")
	}
	if other, ok := h.clients.enter("192.0.2.7/32"); !ok {
		t.Error("another client is refused")
	} else {
		other()
	}

	if status, code, after := sendPDF(t, h, 1); status != http.StatusTooManyRequests || code != webutil.CodeRateLimited || after != "60" {
		t.Errorf("second file: %d %s, Retry-After %q, want 429", status, code, after)
	}
	leave()
	if status, code, _ := sendPDF(t, h, 1); status != http.StatusInternalServerError {
		t.Errorf("after the first file: %d %s, want 500 of the missing database", status, code)
	}
	if len(h.clients.here) != 0 {
		t.Errorf("clients = %v, want none", h.clients.here)
	}
}

// Only one file at a time comes into memory, the next one waits for its turn.
func TestVerifyPDF_Turn(t *testing.T) {
	h := noDatabase(t)
	h.turn <- struct{}{}
	h.timeLimit = time.Millisecond

	if status, code, _ := sendPDF(t, h, 1); status != http.StatusTooManyRequests || code != webutil.CodeRateLimited {
		t.Errorf("another file is in memory: %d %s, want 429", status, code)
	}
}

// The wait for a check ends: the time is over before it starts.
func TestVerifyPDF_TimeLimit(t *testing.T) {
	h := noDatabase(t)
	h.timeLimit = 0

	if status, code, after := sendPDF(t, h, 1); status != http.StatusTooManyRequests || code != webutil.CodeRateLimited || after == "" {
		t.Errorf("no time left: %d %s, Retry-After %q, want 429", status, code, after)
	}
}
