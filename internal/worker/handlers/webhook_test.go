package handlers

import (
	"context"
	"net/http"
	"testing"

	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The receiver wants nothing more, and the worker stops at the moment of its answer.
func TestDeliverWebhook_GoneWhileStopping(t *testing.T) {
	pool, previous := testutil.NewTestDB(t), queries.DB
	queries.New(pool)
	t.Cleanup(func() { queries.DB = previous })
	hooks, org := queries.NewWebhookQueries(pool), testutil.User1.OrganizationID
	hook := &models.Webhook{URL: "https://hook.example", Events: []string{"*"}, Secret: "secret", Enabled: true}
	if err := hooks.CreateWebhook(t.Context(), org, hook); err != nil {
		t.Fatalf("create webhook: %v", err)
	}

	ctx, stop := context.WithCancel(t.Context())
	client := &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		stop()
		return &http.Response{StatusCode: http.StatusGone, Body: http.NoBody, Request: r}, nil
	})}
	if err := deliverWebhook(client)(ctx, jobs.Job{Attempt: 1}, jobs.WebhookDelivery{OrgID: org, WebhookID: hook.ID}); err == nil {
		t.Error("410 gave no error")
	}
	if got, err := hooks.GetWebhook(t.Context(), org, hook.ID); err != nil || got.Enabled {
		t.Errorf("webhook = %+v, %v, want it disabled", got, err)
	}
}
