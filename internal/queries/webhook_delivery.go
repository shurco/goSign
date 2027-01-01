package queries

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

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

// DeleteDeliveriesBefore forgets the log of every organization before the time.
func (q *WebhookQueries) DeleteDeliveriesBefore(ctx context.Context, before time.Time) error {
	_, err := q.db.Exec(ctx, `DELETE FROM webhook_delivery WHERE created_at < $1`, before)
	return err
}
