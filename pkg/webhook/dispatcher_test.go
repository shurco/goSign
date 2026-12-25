package webhook

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/netguard"
)

// A webhook that leads into the network fails at once, with a text for its owner.
func TestDispatcher_ForbiddenAddress(t *testing.T) {
	testutil.UseDNS(t, map[string][]string{"hook.example": {"127.0.0.1"}})
	bodies := make(chan string, 10)
	receiver := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies <- string(body)
	}))
	t.Cleanup(receiver.Close)
	hook := &models.Webhook{URL: strings.Replace(receiver.URL, "127.0.0.1", "hook.example", 1), Events: []string{"*"}, Enabled: true}
	event := &models.WebhookEvent{Type: "submission.completed"}

	err := NewDispatcher(1, time.Second, netguard.Public).Send(t.Context(), hook, event)
	if !errors.Is(err, netguard.ErrForbidden) || !strings.Contains(err.Error(), "hook.example") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("Send = %v, want ErrForbidden with the name of the host and without its address", err)
	}
	if err != nil && strings.Contains(err.Error(), "retries") {
		t.Errorf("Send tried again: %v", err)
	}
	if len(bodies) != 0 {
		t.Fatal("the receiver got the event")
	}

	allowed := netguard.Public.Allow(netip.MustParsePrefix("127.0.0.0/8"))
	if err := NewDispatcher(0, 10*time.Second, allowed).Send(t.Context(), hook, event); err != nil {
		t.Fatalf("Send to an allowed network: %v", err)
	}
	if body := <-bodies; !strings.Contains(body, event.Type) {
		t.Errorf("body = %s", body)
	}
}
