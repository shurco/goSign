package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/internal/testutil/mailbox"
)

const hookSecret = "hidden-hook-secret"

type delivery struct {
	Path, Body, Signature, ID string
}

// hookReceiver is the server of a customer. It answers with the status of the path, or 200.
type hookReceiver struct {
	*httptest.Server
	mu     sync.Mutex
	status map[string]int
	got    []delivery
}

// useReceiver starts a receiver and allows the worker to reach it.
func useReceiver(t *testing.T) *hookReceiver {
	t.Helper()

	previous := config.Data().AllowedPrivateNets
	config.Data().AllowedPrivateNets = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	t.Cleanup(func() { config.Data().AllowedPrivateNets = previous })

	r := &hookReceiver{status: map[string]int{}}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.got = append(r.got, delivery{req.URL.Path, string(body), req.Header.Get("X-Webhook-Signature"), req.Header.Get("X-Webhook-Delivery")})
		w.Header().Set("Location", "/elsewhere")
		if status := r.status[req.URL.Path]; status != 0 {
			w.WriteHeader(status)
		}
		_, _ = io.WriteString(w, "words of the receiver")
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *hookReceiver) answer(path string, status int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status[path] = status
}

// take returns what has come since the last call.
func (r *hookReceiver) take() []delivery {
	r.mu.Lock()
	defer r.mu.Unlock()
	got := r.got
	r.got = nil
	return got
}

func (r *hookReceiver) assertPaths(t *testing.T, step string, want ...string) {
	t.Helper()

	paths := []string{}
	for _, d := range r.take() {
		paths = append(paths, d.Path)
	}
	slices.Sort(paths)
	if !slices.Equal(paths, want) {
		t.Errorf("%s: deliveries to %q, want %q", step, paths, want)
	}
}

// one is take for a test that expects one delivery.
func (r *hookReceiver) one(t *testing.T) delivery {
	t.Helper()

	got := r.take()
	if len(got) != 1 {
		t.Fatalf("deliveries = %+v, want one", got)
	}
	return got[0]
}

func (a accessApp) addWebhook(t *testing.T, orgID, url string, events ...string) string {
	t.Helper()

	if events == nil { // one of the events of finishDocument
		events = []string{signing.EventDocumentCompleted}
	}
	hook := &models.Webhook{URL: url, Events: events, Secret: hookSecret, Enabled: true}
	if err := queries.NewWebhookQueries(a.pool).CreateWebhook(t.Context(), orgID, hook); err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	return hook.ID
}

// runWebhooks runs the jobs that are due after the delay. What a job adds is due in the next round: the
// finished file adds an event, and an event adds its deliveries.
func (a accessApp) runWebhooks(t *testing.T, delay time.Duration) {
	t.Helper()

	mailbox.Register(t, a.pool)
	for range 3 {
		jobs.RunDue(t.Context(), a.pool, time.Now().Add(delay))
	}
}

// finishDocument makes a document of User1 with one signer, who signs it, and returns its id.
func (a accessApp) finishDocument(t *testing.T) string {
	t.Helper()

	user := as(t, testutil.User1, "")
	doc := a.newDocument(t, user, a.newSignable(t, user), 1)
	a.signAll(t, doc)
	return doc.ID
}

// deliveryState is a delivery in the queue together with its webhook.
type deliveryState struct {
	Status, LastError  string
	Attempts, Failures int
	Enabled            bool
}

func (a accessApp) deliveryState(t *testing.T, hookID string) deliveryState {
	t.Helper()

	var s deliveryState
	err := a.pool.QueryRow(t.Context(), `
		SELECT j.status, COALESCE(j.last_error, ''), j.attempts, w.failure_count, w.enabled
		FROM webhook w JOIN job j ON j.kind = 'webhook.deliver' AND j.payload->>'webhook_id' = w.id::text
		WHERE w.id = $1
	`, hookID).Scan(&s.Status, &s.LastError, &s.Attempts, &s.Failures, &s.Enabled)
	if err != nil {
		t.Fatalf("read the delivery: %v", err)
	}
	return s
}
