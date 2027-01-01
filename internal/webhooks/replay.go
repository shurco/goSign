package webhooks

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/queries"
)

// ErrDisabled says that the webhook is switched off: nothing would reach it.
var ErrDisabled = errors.New("the webhook is switched off")

// enabled gives pgx.ErrNoRows if the organization has no such webhook, and ErrDisabled.
func enabled(ctx context.Context, pool *pgxpool.Pool, orgID, webhookID string) error {
	hook, err := queries.NewWebhookQueries(pool).GetWebhook(ctx, orgID, webhookID)
	if err != nil {
		return err
	}
	if !hook.Enabled {
		return ErrDisabled
	}
	return nil
}

// Replay sends a delivery again, with the same header webhook-id: a finished one in another round of
// tries, a waiting one at once. It gives pgx.ErrNoRows if the webhook of the organization has no such
// delivery, and ErrDisabled.
func Replay(ctx context.Context, pool *pgxpool.Pool, orgID, webhookID, deliveryID string) error {
	// What does not exist is told before what cannot be done.
	d, err := queries.NewWebhookQueries(pool).GetDelivery(ctx, orgID, deliveryID)
	if err != nil {
		return err
	}
	if d.WebhookID != webhookID {
		return pgx.ErrNoRows
	}
	if err := enabled(ctx, pool, orgID, webhookID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tries, err := queries.NewWebhookQueries(tx).ResetDelivery(ctx, orgID, webhookID, d.ID)
		if err != nil {
			return err
		}
		// A job of this try can wait in the queue already: the first of the two to save the try wins,
		// and the other finds it saved, see Deliver.
		return enqueueTry(ctx, tx, orgID, d.ID, tries+1)
	})
}

// ReplayFailed sends the failed deliveries of events from the time on again, and tells how many. It
// gives pgx.ErrNoRows if the organization has no such webhook, and ErrDisabled.
func ReplayFailed(ctx context.Context, pool *pgxpool.Pool, orgID, webhookID string, since time.Time) (int, error) {
	if err := enabled(ctx, pool, orgID, webhookID); err != nil {
		return 0, err
	}
	var ids []string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
		ids, err = queries.NewWebhookQueries(tx).ResetFailed(ctx, orgID, webhookID, since)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enqueueTry(ctx, tx, orgID, id, 1); err != nil {
				return err
			}
		}
		return nil
	})
	return len(ids), err
}
