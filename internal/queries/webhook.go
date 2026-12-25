package queries

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
)

const webhookColumns = `id, organization_id, url, events, secret, enabled, last_triggered_at, failure_count, created_at, updated_at`

// WebhookQueries keeps the webhooks of organizations.
type WebhookQueries struct {
	pool *pgxpool.Pool
}

// NewWebhookQueries creates webhook queries.
func NewWebhookQueries(pool *pgxpool.Pool) *WebhookQueries {
	return &WebhookQueries{pool: pool}
}

func scanWebhook(row pgx.Row) (*models.Webhook, error) {
	var (
		webhook   models.Webhook
		eventsRaw []byte
	)
	if err := row.Scan(
		&webhook.ID,
		&webhook.OrganizationID,
		&webhook.URL,
		&eventsRaw,
		&webhook.Secret,
		&webhook.Enabled,
		&webhook.LastTriggeredAt,
		&webhook.FailureCount,
		&webhook.CreatedAt,
		&webhook.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if len(eventsRaw) > 0 {
		if err := json.Unmarshal(eventsRaw, &webhook.Events); err != nil {
			return nil, fmt.Errorf("unmarshal webhook events: %w", err)
		}
	}
	return &webhook, nil
}

func collectWebhooks(rows pgx.Rows) ([]models.Webhook, error) {
	defer rows.Close()

	var webhooks []models.Webhook
	for rows.Next() {
		webhook, err := scanWebhook(rows)
		if err != nil {
			return nil, err
		}
		webhooks = append(webhooks, *webhook)
	}
	return webhooks, rows.Err()
}

// ListWebhooks returns all webhooks of the organization.
func (q *WebhookQueries) ListWebhooks(ctx context.Context, orgID string) ([]models.Webhook, error) {
	rows, err := q.pool.Query(ctx, `
		SELECT `+webhookColumns+`
		FROM webhook
		WHERE organization_id = $1
		ORDER BY created_at DESC
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("queries: list webhooks: %w", err)
	}
	return collectWebhooks(rows)
}

// GetWebhook returns a webhook of the organization, pgx.ErrNoRows if it has no such webhook.
func (q *WebhookQueries) GetWebhook(ctx context.Context, orgID, id string) (*models.Webhook, error) {
	row := q.pool.QueryRow(ctx, `
		SELECT `+webhookColumns+`
		FROM webhook
		WHERE id = $1 AND organization_id = $2
	`, id, orgID)
	return scanWebhook(row)
}

// CreateWebhook inserts a webhook of the organization and fills the generated fields of the model.
func (q *WebhookQueries) CreateWebhook(ctx context.Context, orgID string, webhook *models.Webhook) error {
	eventsJSON, err := json.Marshal(webhook.Events)
	if err != nil {
		return fmt.Errorf("queries: create webhook: %w", err)
	}

	row := q.pool.QueryRow(ctx, `
		INSERT INTO webhook (organization_id, url, events, secret, enabled)
		VALUES ($1, $2, $3::jsonb, $4, $5)
		RETURNING id, organization_id, created_at, updated_at
	`, orgID, webhook.URL, string(eventsJSON), webhook.Secret, webhook.Enabled)
	if err := row.Scan(&webhook.ID, &webhook.OrganizationID, &webhook.CreatedAt, &webhook.UpdatedAt); err != nil {
		return fmt.Errorf("queries: create webhook: %w", err)
	}
	return nil
}

// UpdateWebhook changes a webhook of the organization and fills the model with the stored row,
// pgx.ErrNoRows if the organization has no such webhook. An empty secret keeps the stored one.
func (q *WebhookQueries) UpdateWebhook(ctx context.Context, orgID string, webhook *models.Webhook) error {
	eventsJSON, err := json.Marshal(webhook.Events)
	if err != nil {
		return fmt.Errorf("queries: update webhook: %w", err)
	}

	stored, err := scanWebhook(q.pool.QueryRow(ctx, `
		UPDATE webhook
		SET url = $3, events = $4::jsonb, secret = COALESCE(NULLIF($5, ''), secret), enabled = $6, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
		RETURNING `+webhookColumns+`
	`, webhook.ID, orgID, webhook.URL, string(eventsJSON), webhook.Secret, webhook.Enabled))
	if err != nil {
		return err
	}
	*webhook = *stored
	return nil
}

// DeleteWebhook removes a webhook, pgx.ErrNoRows if the organization has no such webhook.
func (q *WebhookQueries) DeleteWebhook(ctx context.Context, orgID, id string) error {
	return changeOne(ctx, q.pool, `DELETE FROM webhook WHERE id = $1 AND organization_id = $2`, id, orgID)
}

// EnabledWebhooksForEvent returns the enabled webhooks of the organization that want the event type,
// none if it is archived: its signers still finish their documents.
func (q *WebhookQueries) EnabledWebhooksForEvent(ctx context.Context, orgID, eventType string) ([]models.Webhook, error) {
	eventsJSON, err := json.Marshal([]string{eventType})
	if err != nil {
		return nil, fmt.Errorf("queries: webhooks for event: %w", err)
	}

	rows, err := q.pool.Query(ctx, `
		SELECT `+webhookColumns+`
		FROM webhook
		WHERE organization_id = $1
		  AND enabled = true
		  AND EXISTS (SELECT 1 FROM organization o WHERE o.id = organization_id AND o.archived_at IS NULL)
		  AND (events @> $2::jsonb OR events @> '["*"]'::jsonb)
		ORDER BY last_triggered_at ASC NULLS FIRST
	`, orgID, string(eventsJSON))
	if err != nil {
		return nil, fmt.Errorf("queries: webhooks for event: %w", err)
	}
	return collectWebhooks(rows)
}

// MarkTriggered records a successful delivery and resets the failure counter.
func (q *WebhookQueries) MarkTriggered(ctx context.Context, orgID, webhookID string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE webhook
		SET last_triggered_at = NOW(), failure_count = 0
		WHERE id = $1 AND organization_id = $2
	`, webhookID, orgID)
	return err
}

// MarkFailed increments the failure counter and disables the webhook once
// disableAfter consecutive failures are reached.
func (q *WebhookQueries) MarkFailed(ctx context.Context, orgID, webhookID string, disableAfter int) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE webhook
		SET failure_count = failure_count + 1,
		    enabled = CASE WHEN failure_count + 1 >= $3 THEN false ELSE enabled END
		WHERE id = $1 AND organization_id = $2
	`, webhookID, orgID, disableAfter)
	return err
}
