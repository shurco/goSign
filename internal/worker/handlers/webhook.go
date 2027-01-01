package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/webhooks"
)

func webhookEvent(ctx context.Context, _ jobs.Job, p jobs.WebhookEvent) error {
	return webhooks.Publish(ctx, queries.DB.Pool, p)
}

// deliverWebhook takes the pool for each job, as documents does.
func deliverWebhook(client *http.Client, hideAnswers bool) func(context.Context, jobs.Job, jobs.WebhookDelivery) error {
	return func(ctx context.Context, job jobs.Job, p jobs.WebhookDelivery) error {
		return webhooks.Deliver(queries.DB.Pool, client, hideAnswers)(ctx, job, p)
	}
}

// webhookDisabled sends the email about a webhook that the server has switched off. A webhook that
// is on again, or gone, and a person who no longer looks after it, need none.
func webhookDisabled(ctx context.Context, job jobs.Job, p jobs.WebhookDisabled) error {
	q := queries.NewWebhookQueries(queries.DB.Pool)
	hook, err := q.GetWebhook(ctx, p.OrgID, p.WebhookID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && hook.Enabled {
		return nil
	}
	if err != nil {
		return err
	}
	admin, err := q.WebhookAdmin(ctx, p.OrgID, p.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return mail.Send(ctx, "webhook_disabled", admin.Locale, admin.Email, mail.Vars{ID: job.ID, Data: map[string]any{
		"OrganizationName": admin.OrganizationName,
		"Link":             config.Data().AppLink("/settings/webhooks"),
	}})
}
