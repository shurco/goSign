package queries

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/logging"
)

// EmailTemplateQueries handles email template database operations
type EmailTemplateQueries struct {
	*pgxpool.Pool
}

const emailTemplateColumns = `id, organization_id, name, locale, subject, content, is_system, created_at, updated_at`

func scanEmailTemplate(row pgx.Row) (*models.EmailTemplate, error) {
	var template models.EmailTemplate
	var subject sql.NullString
	err := row.Scan(
		&template.ID,
		&template.OrganizationID,
		&template.Name,
		&template.Locale,
		&subject,
		&template.Content,
		&template.IsSystem,
		&template.CreatedAt,
		&template.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	template.Subject = subject.String
	return &template, nil
}

// GetEmailTemplate retrieves an email template by name and locale: the one of the organization, else the system one.
// An empty organizationID looks for the system template only.
func (q *EmailTemplateQueries) GetEmailTemplate(ctx context.Context, name string, locale string, organizationID string) (*models.EmailTemplate, error) {
	if locale == "" {
		locale = "en"
	}

	return scanEmailTemplate(q.QueryRow(ctx, `
		SELECT `+emailTemplateColumns+`
		FROM email_template
		WHERE name = $1 AND locale = $2 AND (organization_id = NULLIF($3, '')::uuid OR organization_id IS NULL)
		ORDER BY organization_id NULLS LAST
		LIMIT 1
	`, name, locale, organizationID))
}

// GetAllEmailTemplates retrieves the email templates of the organization and the system ones.
// An empty organizationID gives the system templates only.
func (q *EmailTemplateQueries) GetAllEmailTemplates(ctx context.Context, organizationID string, locale *string) ([]models.EmailTemplate, error) {
	query := `
		SELECT ` + emailTemplateColumns + `
		FROM email_template
		WHERE (organization_id = NULLIF($1, '')::uuid OR organization_id IS NULL) AND ($2::text IS NULL OR locale = $2)
		ORDER BY name, locale, organization_id NULLS LAST
	`
	args := []any{organizationID, locale}

	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		logging.Log.Err(err).
			Str("query", query).
			Interface("args", args).
			Msg("Failed to query email templates")
		return nil, fmt.Errorf("failed to query email templates: %w", err)
	}
	defer rows.Close()

	var templates []models.EmailTemplate
	for rows.Next() {
		template, err := scanEmailTemplate(rows)
		if err != nil {
			return nil, err
		}
		templates = append(templates, *template)
	}

	return templates, nil
}

// CreateEmailTemplate creates a new email template of the organization in template.OrganizationID.
func (q *EmailTemplateQueries) CreateEmailTemplate(ctx context.Context, template *models.EmailTemplate) error {
	if template.Locale == "" {
		template.Locale = "en"
	}

	query := `
		INSERT INTO email_template (id, organization_id, name, locale, subject, content, is_system, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	template.ID = uuid.New().String()
	now := time.Now()
	if template.CreatedAt.IsZero() {
		template.CreatedAt = now
	}
	if template.UpdatedAt.IsZero() {
		template.UpdatedAt = now
	}

	_, err := q.Exec(ctx, query,
		template.ID,
		template.OrganizationID,
		template.Name,
		template.Locale,
		template.Subject,
		template.Content,
		template.IsSystem,
		template.CreatedAt,
		template.UpdatedAt,
	)

	if err != nil {
		logging.Log.Err(err)
		return err
	}

	return nil
}

// UpdateEmailTemplate updates an existing email template
func (q *EmailTemplateQueries) UpdateEmailTemplate(ctx context.Context, id string, template *models.EmailTemplate) error {
	query := `
		UPDATE email_template
		SET subject = $1, content = $2, updated_at = $3
		WHERE id = $4 AND is_system = FALSE
	`

	template.UpdatedAt = time.Now()

	result, err := q.Exec(ctx, query,
		template.Subject,
		template.Content,
		template.UpdatedAt,
		id,
	)

	if err != nil {
		logging.Log.Err(err)
		return err
	}

	if result.RowsAffected() == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// DeleteEmailTemplate deletes an email template (only non-system templates)
func (q *EmailTemplateQueries) DeleteEmailTemplate(ctx context.Context, id string) error {
	query := `
		DELETE FROM email_template
		WHERE id = $1 AND is_system = FALSE
	`

	result, err := q.Exec(ctx, query, id)
	if err != nil {
		logging.Log.Err(err)
		return err
	}

	if result.RowsAffected() == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// GetEmailTemplateByID retrieves an email template by ID
func (q *EmailTemplateQueries) GetEmailTemplateByID(ctx context.Context, id string) (*models.EmailTemplate, error) {
	return scanEmailTemplate(q.QueryRow(ctx, `SELECT `+emailTemplateColumns+` FROM email_template WHERE id = $1`, id))
}
