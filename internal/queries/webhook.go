package queries

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
)

// webhookColumns leave out the secret: only a delivery needs it.
const webhookColumns = `id, organization_id, url, events, enabled, disabled_reason, last_triggered_at, failure_count, created_at, updated_at, secret <> ''`

// WebhookQueries keeps the webhooks of organizations.
type WebhookQueries struct {
	db Querier
}

// NewWebhookQueries creates webhook queries over a pool or a transaction.
func NewWebhookQueries(db Querier) *WebhookQueries {
	return &WebhookQueries{db: db}
}

// scanWebhook reads webhookColumns and what the query has after them.
func scanWebhook(row pgx.Row, more ...any) (*models.Webhook, error) {
	var (
		webhook   models.Webhook
		eventsRaw []byte
	)
	if err := row.Scan(append([]any{
		&webhook.ID,
		&webhook.OrganizationID,
		&webhook.URL,
		&eventsRaw,
		&webhook.Enabled,
		&webhook.DisabledReason,
		&webhook.LastTriggeredAt,
		&webhook.FailureCount,
		&webhook.CreatedAt,
		&webhook.UpdatedAt,
		&webhook.SecretSet,
	}, more...)...); err != nil {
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
	rows, err := q.db.Query(ctx, `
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
	row := q.db.QueryRow(ctx, `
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

	secret, err := sealSecret(webhook.Secret)
	if err != nil {
		return fmt.Errorf("queries: create webhook: %w", err)
	}

	row := q.db.QueryRow(ctx, `
		INSERT INTO webhook (organization_id, url, events, secret, enabled)
		VALUES ($1, $2, $3::jsonb, $4, $5)
		RETURNING id, organization_id, created_at, updated_at
	`, orgID, webhook.URL, string(eventsJSON), secret, webhook.Enabled)
	if err := row.Scan(&webhook.ID, &webhook.OrganizationID, &webhook.CreatedAt, &webhook.UpdatedAt); err != nil {
		return fmt.Errorf("queries: create webhook: %w", err)
	}
	webhook.SecretSet = webhook.Secret != ""
	return nil
}

// UpdateWebhook changes a webhook of the organization and fills the model with the stored row,
// pgx.ErrNoRows if the organization has no such webhook. An empty secret keeps the stored one.
// To enable a disabled webhook also resets its failure counter and why it was disabled. A new secret
// also ends the time of the one before a rotation.
func (q *WebhookQueries) UpdateWebhook(ctx context.Context, orgID string, webhook *models.Webhook) error {
	eventsJSON, err := json.Marshal(webhook.Events)
	if err != nil {
		return fmt.Errorf("queries: update webhook: %w", err)
	}
	secret, err := sealSecret(webhook.Secret)
	if err != nil {
		return fmt.Errorf("queries: update webhook: %w", err)
	}

	stored, err := scanWebhook(q.db.QueryRow(ctx, `
		UPDATE webhook
		SET url = $3, events = $4::jsonb, secret = COALESCE(NULLIF($5, ''), secret), enabled = $6, updated_at = NOW(),
		    previous_secret = CASE WHEN $5 = '' THEN previous_secret ELSE '' END,
		    failure_count = CASE WHEN $6 AND NOT enabled THEN 0 ELSE failure_count END,
		    disabled_reason = CASE WHEN $6 THEN '' ELSE disabled_reason END
		WHERE id = $1 AND organization_id = $2
		RETURNING `+webhookColumns+`
	`, webhook.ID, orgID, webhook.URL, string(eventsJSON), secret, webhook.Enabled))
	if err != nil {
		return err
	}
	*webhook = *stored
	return nil
}

// RotateSecret gives a webhook of the organization a new secret and keeps the one before for a day:
// until then both sign the deliveries. It returns the webhook and the end of that day, nil if there
// was no secret before. It gives pgx.ErrNoRows if the organization has no such webhook.
func (q *WebhookQueries) RotateSecret(ctx context.Context, orgID, id, secret string) (*models.Webhook, *time.Time, error) {
	sealed, err := sealSecret(secret)
	if err != nil {
		return nil, nil, fmt.Errorf("queries: rotate the secret: %w", err)
	}
	var until *time.Time
	webhook, err := scanWebhook(q.db.QueryRow(ctx, `
		UPDATE webhook
		SET previous_secret = secret, previous_secret_until = CASE WHEN secret <> '' THEN NOW() + interval '24 hours' END,
		    secret = $3, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
		RETURNING `+webhookColumns+`, previous_secret_until
	`, id, orgID, sealed), &until)
	return webhook, until, err
}

// ForgetOldSecrets removes, in every organization, the secrets before a rotation that sign no more.
func (q *WebhookQueries) ForgetOldSecrets(ctx context.Context) error {
	_, err := q.db.Exec(ctx, `
		UPDATE webhook SET previous_secret = '', previous_secret_until = NULL WHERE previous_secret_until <= NOW()
	`)
	return err
}

// DeleteWebhook removes a webhook, pgx.ErrNoRows if the organization has no such webhook.
func (q *WebhookQueries) DeleteWebhook(ctx context.Context, orgID, id string) error {
	return changeOne(ctx, q.db, `DELETE FROM webhook WHERE id = $1 AND organization_id = $2`, id, orgID)
}

// openWebhookSQL is true for a webhook that gets events. An archived organization has none, though
// its signers still finish their documents.
const openWebhookSQL = `enabled AND EXISTS (SELECT 1 FROM organization o WHERE o.id = organization_id AND o.archived_at IS NULL)`

// EnabledWebhooksForEvent returns the ids of the webhooks of the organization that want the event type.
func (q *WebhookQueries) EnabledWebhooksForEvent(ctx context.Context, orgID, eventType string) ([]string, error) {
	rows, err := q.db.Query(ctx, `
		SELECT id
		FROM webhook
		WHERE organization_id = $1 AND `+openWebhookSQL+`
		  AND (events @> jsonb_build_array($2::text) OR events @> '["*"]'::jsonb)
	`, orgID, eventType)
	if err != nil {
		return nil, fmt.Errorf("queries: webhooks for event: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// WebhookForDelivery returns a webhook with its secrets, as no other query does. It gives
// pgx.ErrNoRows if the webhook is deleted or disabled or its organization is archived, and
// ErrSecretUnreadable.
func (q *WebhookQueries) WebhookForDelivery(ctx context.Context, orgID, id string) (*models.Webhook, error) {
	var stored, previous string
	webhook, err := scanWebhook(q.db.QueryRow(ctx, `
		SELECT `+webhookColumns+`, secret, CASE WHEN previous_secret_until > NOW() THEN previous_secret ELSE '' END
		FROM webhook
		WHERE id = $1 AND organization_id = $2 AND `+openWebhookSQL+`
	`, id, orgID), &stored, &previous)
	if err != nil {
		return nil, err
	}
	webhook.Secret, err = openSecret("webhook", webhook.ID, stored)
	// A secret before that cannot be read does not stop the deliveries: a rotation is the way out of
	// an unreadable secret.
	webhook.PreviousSecret, _ = openSecret("webhook", webhook.ID, previous)
	return webhook, err
}

// MarkTriggered records a successful delivery and resets the failure counter.
func (q *WebhookQueries) MarkTriggered(ctx context.Context, orgID, webhookID string) error {
	_, err := q.db.Exec(ctx, `
		UPDATE webhook
		SET last_triggered_at = NOW(), failure_count = 0
		WHERE id = $1 AND organization_id = $2
	`, webhookID, orgID)
	return err
}

// MarkFailed counts a delivery that has failed for good.
func (q *WebhookQueries) MarkFailed(ctx context.Context, orgID, webhookID string) error {
	_, err := q.db.Exec(ctx, `
		UPDATE webhook SET failure_count = failure_count + 1 WHERE id = $1 AND organization_id = $2
	`, webhookID, orgID)
	return err
}

// DisableGone switches off a webhook whose receiver wants nothing more. The answer is to a request of
// the time since: a webhook that a person has changed after it may lead somewhere else by now.
func (q *WebhookQueries) DisableGone(ctx context.Context, orgID, webhookID string, since time.Time) error {
	_, err := q.db.Exec(ctx, `
		UPDATE webhook SET enabled = false, disabled_reason = 'gone'
		WHERE id = $1 AND organization_id = $2 AND enabled AND updated_at < $3::timestamptz
	`, webhookID, orgID, since)
	return err
}

// DisableFailing switches off a webhook that nothing has reached since the time, and tells whether it
// did. A webhook that a person has changed since then keeps its chance.
func (q *WebhookQueries) DisableFailing(ctx context.Context, orgID, webhookID string, since time.Time) (bool, error) {
	// The casts: the columns have no time zone, and PostgreSQL converts them with the one that wrote them.
	tag, err := q.db.Exec(ctx, `
		UPDATE webhook SET enabled = false, disabled_reason = 'failing'
		WHERE id = $1 AND organization_id = $2 AND enabled
		  AND (last_triggered_at IS NULL OR last_triggered_at < $3::timestamptz) AND updated_at < $3::timestamptz
	`, webhookID, orgID, since)
	return tag.RowsAffected() == 1, err
}

// adminRoles are the members who hear that the server has switched a webhook off.
const adminRoles = `('owner', 'admin')`

// WebhookAdmins returns the ids of the owners and administrators of the organization, without
// archived users.
func (q *WebhookQueries) WebhookAdmins(ctx context.Context, orgID string) ([]string, error) {
	rows, err := q.db.Query(ctx, `
		SELECT m.user_id
		FROM organization_member m
		JOIN "user" u ON u.id = m.user_id AND u.archived_at IS NULL
		WHERE m.organization_id = $1 AND m.role IN `+adminRoles, orgID)
	if err != nil {
		return nil, fmt.Errorf("queries: administrators of webhooks: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Admin is where the email about a webhook goes.
type Admin struct{ Email, Locale, OrganizationName string }

// WebhookAdmin returns an owner or administrator of the organization, pgx.ErrNoRows if the user is
// none any more.
func (q *WebhookQueries) WebhookAdmin(ctx context.Context, orgID, userID string) (Admin, error) {
	var a Admin
	err := q.db.QueryRow(ctx, `
		SELECT u.email, COALESCE(u.preferred_locale, ''), o.name
		FROM organization_member m
		JOIN "user" u ON u.id = m.user_id AND u.archived_at IS NULL
		JOIN organization o ON o.id = m.organization_id
		WHERE m.organization_id = $1 AND m.user_id = $2 AND m.role IN `+adminRoles, orgID, userID).
		Scan(&a.Email, &a.Locale, &a.OrganizationName)
	return a, err
}
