package queries

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
)

// maxAttempts of a delivery stay in the log.
const maxAttempts = 10

// AddDelivery stores an event for a webhook of the organization and returns the id of the delivery.
// It gives pgx.ErrNoRows if the webhook has the event already, or the organization has no such webhook.
func (q *WebhookQueries) AddDelivery(ctx context.Context, orgID, webhookID, eventID, eventType, payload string) (string, error) {
	var id string
	err := q.db.QueryRow(ctx, `
		INSERT INTO webhook_delivery (organization_id, webhook_id, event_id, event_type, payload, next_attempt_at)
		SELECT organization_id, id, $3, $4, $5, NOW() FROM webhook WHERE id = $2 AND organization_id = $1
		ON CONFLICT (webhook_id, event_id) DO NOTHING
		RETURNING id
	`, orgID, webhookID, eventID, eventType, payload).Scan(&id)
	return id, err
}

// GetDelivery returns a delivery of the organization, pgx.ErrNoRows if it has no such delivery.
func (q *WebhookQueries) GetDelivery(ctx context.Context, orgID, id string) (*models.WebhookDelivery, error) {
	var (
		d        models.WebhookDelivery
		attempts []byte
	)
	err := q.db.QueryRow(ctx, `
		SELECT id, organization_id, webhook_id, event_id, event_type, payload, state, tries, attempts,
		       next_attempt_at, created_at, delivered_at
		FROM webhook_delivery
		WHERE id = $1 AND organization_id = $2
	`, id, orgID).Scan(&d.ID, &d.OrganizationID, &d.WebhookID, &d.EventID, &d.EventType, &d.Payload, &d.State, &d.Tries,
		&attempts, &d.NextAttemptAt, &d.CreatedAt, &d.DeliveredAt)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(attempts, &d.Attempts); err != nil {
		return nil, fmt.Errorf("queries: attempts of the delivery %s: %w", id, err)
	}
	return &d, nil
}

// SaveAttempt writes what the last try has done: the state, the log and the next try of d. It gives
// pgx.ErrNoRows if this try is saved already, or the delivery does not wait any more.
func (q *WebhookQueries) SaveAttempt(ctx context.Context, orgID string, d *models.WebhookDelivery) error {
	attempts, err := json.Marshal(d.Attempts[max(0, len(d.Attempts)-maxAttempts):])
	if err != nil {
		return fmt.Errorf("queries: save attempt: %w", err)
	}
	return changeOne(ctx, q.db, `
		UPDATE webhook_delivery
		SET state = $3, tries = $4, attempts = $5::jsonb, next_attempt_at = $6, delivered_at = $7
		WHERE id = $1 AND organization_id = $2 AND state = 'pending' AND tries = $4 - 1
	`, d.ID, orgID, d.State, d.Tries, string(attempts), d.NextAttemptAt, d.DeliveredAt)
}

// ListDeliveries returns a part of the log of a webhook of the organization, the newest first, and
// the cursor of the next part.
func (q *WebhookQueries) ListDeliveries(ctx context.Context, orgID, webhookID string, after Cursor, limit int) ([]models.DeliverySummary, string, error) {
	rows, err := q.db.Query(ctx, `
		SELECT id::text, event_id, event_type, coalesce(payload::jsonb->'data'->>'document_id', ''), state, tries,
		       attempts <> '[]', coalesce((attempts->-1->>'status')::int, 0), created_at, next_attempt_at
		FROM webhook_delivery
		WHERE organization_id = $1 AND webhook_id = $2 AND created_at <= $3 AND (created_at < $3 OR id > $4)
		ORDER BY created_at DESC, id
		LIMIT $5
	`, orgID, webhookID, after.At, after.ID, limit+1)
	if err != nil {
		return nil, "", fmt.Errorf("queries: list deliveries: %w", err)
	}
	deliveries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[models.DeliverySummary])
	if err != nil {
		return nil, "", fmt.Errorf("queries: list deliveries: %w", err)
	}
	page, next := cut(deliveries, limit, func(d models.DeliverySummary) Cursor { return Cursor{At: d.CreatedAt, ID: d.ID} })
	return page, next, nil
}

// resetDeliveries starts another round of tries for finished deliveries, and brings the next try of
// a waiting one to now. The event keeps its id, so the receiver knows it again.
const resetDeliveries = `UPDATE webhook_delivery
	SET state = 'pending', tries = CASE WHEN state = 'pending' THEN tries ELSE 0 END, next_attempt_at = NOW(), delivered_at = NULL
	WHERE organization_id = $1 AND webhook_id = $2 AND `

// ResetDelivery makes one delivery wait for a try now, and returns the tries of its round so far. It
// gives pgx.ErrNoRows if the webhook of the organization has no such delivery.
func (q *WebhookQueries) ResetDelivery(ctx context.Context, orgID, webhookID, id string) (int, error) {
	var tries int
	err := q.db.QueryRow(ctx, resetDeliveries+`id = $3 RETURNING tries`, orgID, webhookID, id).Scan(&tries)
	return tries, err
}

// ResetFailed makes the failed deliveries of events from the time on wait again, and returns their ids.
func (q *WebhookQueries) ResetFailed(ctx context.Context, orgID, webhookID string, since time.Time) ([]string, error) {
	rows, err := q.db.Query(ctx, resetDeliveries+`state = 'failed' AND created_at >= $3 RETURNING id::text`, orgID, webhookID, since)
	if err != nil {
		return nil, fmt.Errorf("queries: reset failed deliveries: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// DeleteDeliveriesBefore forgets the log of every organization before the time.
func (q *WebhookQueries) DeleteDeliveriesBefore(ctx context.Context, before time.Time) error {
	_, err := q.db.Exec(ctx, `DELETE FROM webhook_delivery WHERE created_at < $1`, before)
	return err
}
