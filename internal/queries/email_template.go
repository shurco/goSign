package queries

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/models"
)

// EmailTemplateQueries handles the emails that organizations have written themselves
type EmailTemplateQueries struct {
	*pgxpool.Pool
}

// GetEmailTemplates returns what the organization has written for the names and locales.
func (q *EmailTemplateQueries) GetEmailTemplates(ctx context.Context, orgID string, names, locales []string) ([]models.EmailTemplate, error) {
	rows, err := q.Query(ctx, `
		SELECT name, locale, COALESCE(subject, ''), content, updated_at
		FROM email_template
		WHERE organization_id = $1 AND name = ANY($2) AND locale = ANY($3)
	`, orgID, names, locales)
	if err != nil {
		return nil, fmt.Errorf("failed to get email templates: %w", err)
	}
	templates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.EmailTemplate, error) {
		template := models.EmailTemplate{Custom: true}
		err := row.Scan(&template.Name, &template.Locale, &template.Subject, &template.Content, &template.UpdatedAt)
		return template, err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get email templates: %w", err)
	}
	return templates, nil
}

// SaveEmailTemplate stores the text of the organization for the name and locale.
func (q *EmailTemplateQueries) SaveEmailTemplate(ctx context.Context, orgID, name, locale, subject, content string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO email_template (organization_id, name, locale, subject, content)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (organization_id, name, locale) WHERE organization_id IS NOT NULL
		DO UPDATE SET subject = EXCLUDED.subject, content = EXCLUDED.content, updated_at = now()
	`, orgID, name, locale, subject, content)
	if err != nil {
		return fmt.Errorf("failed to save email template: %w", err)
	}
	return nil
}

// DeleteEmailTemplate removes the text of the organization, if there is one.
func (q *EmailTemplateQueries) DeleteEmailTemplate(ctx context.Context, orgID, name, locale string) error {
	_, err := q.Exec(ctx, `DELETE FROM email_template WHERE organization_id = $1 AND name = $2 AND locale = $3`, orgID, name, locale)
	if err != nil {
		return fmt.Errorf("failed to delete email template: %w", err)
	}
	return nil
}
