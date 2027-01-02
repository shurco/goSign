package webhooks

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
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
// tries, a waiting one at once and beside its schedule, see jobs.WebhookDelivery. It gives
// pgx.ErrNoRows if the webhook of the organization has no such delivery, and ErrDisabled.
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
	if d.State == models.DeliveryPending {
		try := jobs.WebhookDelivery{OrgID: orgID, DeliveryID: d.ID, Try: d.Tries + 1, Manual: true}
		return jobs.Enqueue(ctx, pool, jobs.KindWebhookDeliver, try, time.Time{})
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		err := queries.NewWebhookQueries(tx).ResetDelivery(ctx, orgID, webhookID, d.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // sent again just now by somebody else
		}
		if err != nil {
			return err
		}
		return enqueueTry(ctx, tx, orgID, d.ID, 1)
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
