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

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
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
	_, err = add(ctx, pool, e.OrgID, hooks, body{ID: e.EventID, Type: e.Type, Timestamp: e.OccurredAt, Data: data})
	return err
}

// Ping sends a test event to one webhook and returns the id of its delivery. It gives pgx.ErrNoRows
// if the organization has no such webhook, and ErrDisabled.
func Ping(ctx context.Context, pool *pgxpool.Pool, orgID, webhookID string) (string, error) {
	if err := enabled(ctx, pool, orgID, webhookID); err != nil {
		return "", err
	}
	event := body{ID: "ping_" + rand.Text(), Type: eventPing, Timestamp: time.Now(), Data: map[string]any{}}
	ids, err := add(ctx, pool, orgID, []string{webhookID}, event)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", pgx.ErrNoRows // deleted just now
	}
	return ids[0], nil
}

// add stores the deliveries and their first tries, all or none, and returns the ids of the new ones.
func add(ctx context.Context, pool *pgxpool.Pool, orgID string, hooks []string, event body) ([]string, error) {
	payload, err := json.Marshal(event)
	if err != nil {
		return nil, jobs.Permanent(err)
	}
	var ids []string
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		ids = nil
		q := queries.NewWebhookQueries(tx)
		for _, webhookID := range hooks {
			id, err := q.AddDelivery(ctx, orgID, webhookID, event.ID, event.Type, string(payload))
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if err := enqueueTry(ctx, tx, orgID, id, 1); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return nil
	})
	return ids, err
}

// enqueueTry adds the job of a try that is due now.
func enqueueTry(ctx context.Context, tx pgx.Tx, orgID, deliveryID string, number int) error {
	try := jobs.WebhookDelivery{OrgID: orgID, DeliveryID: deliveryID, Try: number}
	return jobs.Enqueue(ctx, tx, jobs.KindWebhookDeliver, try, time.Time{})
}

// Purge forgets the deliveries that are older than the log, and the rotated secrets whose day is over.
func Purge(ctx context.Context, pool *pgxpool.Pool) error {
	q := queries.NewWebhookQueries(pool)
	return errors.Join(q.DeleteDeliveriesBefore(ctx, time.Now().Add(-logKept)), q.ForgetOldSecrets(ctx))
}
