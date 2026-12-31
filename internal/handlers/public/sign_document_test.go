package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// The route is public: only some requests may wait, and only one of them has the document in memory.
func TestSignDocument_Turn(t *testing.T) {
	turn := make(chan struct{}, 1)
	h := NewSignHandler(nil, nil, nil, nil, turn)
	ended, cancel := context.WithCancel(t.Context())
	cancel()

	done, ok := h.takeTurn(t.Context())
	if !ok || len(turn) != 1 {
		t.Fatalf("free server: ok = %t, turn taken %d times", ok, len(turn))
	}
	if _, second := h.takeTurn(ended); second {
		t.Error("two documents at the same time")
	}
	done()
	if len(turn) != 0 || len(h.places) != 0 {
		t.Errorf("after done: %d turns and %d places are taken", len(turn), len(h.places))
	}

	for range cap(h.places) {
		h.places <- struct{}{}
	}
	if _, ok := h.takeTurn(t.Context()); ok || len(turn) != 0 {
		t.Error("all places are taken, but the request was let in")
	}
}

// One link cannot take the places of all others: its second request is refused while the first one is here.
func TestSignDocument_OneOfALink(t *testing.T) {
	h := NewSignHandler(nil, nil, nil, nil, make(chan struct{}, 1)) // no service: the refusal reads nothing
	leave, ok := h.signers.enter("first")
	if !ok {
		t.Fatal("the first request is refused")
	}
	defer leave()
	if other, ok := h.signers.enter("second"); !ok {
		t.Error("another link is refused")
	} else {
		other()
	}

	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Get("/sign/:token/document", h.Document)
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/sign/first/document", nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if after := response.Header.Get(fiber.HeaderRetryAfter); response.StatusCode != http.StatusTooManyRequests || after != "60" {
		t.Errorf("second request: %d, Retry-After %q, want 429", response.StatusCode, after)
	}
}
