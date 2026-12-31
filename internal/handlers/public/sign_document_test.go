package handlers

import (
	"context"
	"testing"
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
