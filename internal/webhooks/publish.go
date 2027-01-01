// Package webhooks tells the systems of an organization what happened, as the Standard Webhooks
// specification describes it. The queue of internal/jobs carries the work: webhook.event makes one
// delivery for each webhook, and webhook.deliver is one try to send it. The state of a delivery and
// of its retries is in the table webhook_delivery.
//
// A delivery arrives at least once, and the order is not promised: a receiver remembers the header
// webhook-id and compares data.seq, the number of the event in the journal of its document.
package webhooks

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/queries"
)

// eventPing is sent to one webhook on request, to try it. Nobody subscribes to it.
const eventPing = "ping"

// logKept is how long the log of the deliveries stays.
const logKept = 30 * 24 * time.Hour

// body is what a receiver gets. The signature covers the id too.
type body struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Timestamp time.Time      `json:"timestamp"` // of the event, not of the try
	Data      map[string]any `json:"data"`
}

// Publish makes one delivery of the event for each webhook that wants it. If it runs again, the
// deliveries that exist stay as they are. The job of the event is in the transaction of the change,
// see signing.announce, so a change that is rolled back sends nothing.
func Publish(ctx context.Context, pool *pgxpool.Pool, e jobs.WebhookEvent) error {
	hooks, err := queries.NewWebhookQueries(pool).EnabledWebhooksForEvent(ctx, e.OrgID, e.Type)
	if err != nil || len(hooks) == 0 {
		return err
	}
	data := map[string]any{"seq": e.Seq}
	maps.Copy(data, e.Data)
	return add(ctx, pool, e.OrgID, hooks, body{ID: e.EventID, Type: e.Type, Timestamp: e.OccurredAt, Data: data})
}

// Ping sends a test event to one webhook. It gives pgx.ErrNoRows if the organization has no such
// webhook.
func Ping(ctx context.Context, pool *pgxpool.Pool, orgID, webhookID string) error {
	if _, err := queries.NewWebhookQueries(pool).GetWebhook(ctx, orgID, webhookID); err != nil {
		return err
	}
	event := body{ID: "ping_" + rand.Text(), Type: eventPing, Timestamp: time.Now(), Data: map[string]any{}}
	return add(ctx, pool, orgID, []string{webhookID}, event)
}

// add stores the deliveries and their first tries, all or none.
func add(ctx context.Context, pool *pgxpool.Pool, orgID string, hooks []string, event body) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return jobs.Permanent(err)
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := queries.NewWebhookQueries(tx)
		for _, webhookID := range hooks {
			id, err := q.AddDelivery(ctx, orgID, webhookID, event.ID, event.Type, string(payload))
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			try := jobs.WebhookDelivery{OrgID: orgID, DeliveryID: id, Try: 1}
			if err := jobs.Enqueue(ctx, tx, jobs.KindWebhookDeliver, try, time.Time{}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Purge forgets the deliveries that are older than the log.
func Purge(ctx context.Context, pool *pgxpool.Pool) error {
	return queries.NewWebhookQueries(pool).DeleteDeliveriesBefore(ctx, time.Now().Add(-logKept))
}
