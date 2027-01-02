package handlers

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/queries"
)

// exportReady tells who has asked for an export that it can be downloaded. An export that is gone or too
// old, and a person who may no longer download it, need no email.
func exportReady(ctx context.Context, job jobs.Job, p jobs.Export) error {
	e, err := queries.NewExportQueries(queries.DB.Pool).Get(ctx, p.OrgID, p.ExportID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (e.FileID == "" || e.RequestedBy == "") {
		return nil
	}
	if err != nil {
		return err
	}
	// The owners and administrators, who look after webhooks, are the ones who may export.
	admin, err := queries.NewWebhookQueries(queries.DB.Pool).WebhookAdmin(ctx, p.OrgID, e.RequestedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return mail.Send(ctx, "export_ready", admin.Locale, admin.Email, mail.Vars{ID: job.ID, Data: map[string]any{
		"OrganizationName": admin.OrganizationName,
		"Link":             config.Data().AppLink("/settings/exports"),
	}})
}
