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
// An empty orgID looks for the system template only.
func (q *EmailTemplateQueries) GetEmailTemplate(ctx context.Context, orgID, name, locale string) (*models.EmailTemplate, error) {
	if locale == "" {
		locale = "en"
	}

	return scanEmailTemplate(q.QueryRow(ctx, `
		SELECT `+emailTemplateColumns+`
		FROM email_template
		WHERE name = $1 AND locale = $2 AND (organization_id = NULLIF($3, '')::uuid OR organization_id IS NULL)
		ORDER BY organization_id NULLS LAST
		LIMIT 1
	`, name, locale, orgID))
}

// GetAllEmailTemplates retrieves the email templates of the organization and the system ones.
// An empty orgID gives the system templates only.
func (q *EmailTemplateQueries) GetAllEmailTemplates(ctx context.Context, orgID string, locale *string) ([]models.EmailTemplate, error) {
	query := `
		SELECT ` + emailTemplateColumns + `
		FROM email_template
		WHERE (organization_id = NULLIF($1, '')::uuid OR organization_id IS NULL) AND ($2::text IS NULL OR locale = $2)
		ORDER BY name, locale, organization_id NULLS LAST
	`
	args := []any{orgID, locale}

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

	return templates, rows.Err()
}

// CreateEmailTemplate creates a new email template of the organization.
func (q *EmailTemplateQueries) CreateEmailTemplate(ctx context.Context, orgID string, template *models.EmailTemplate) error {
	if template.Locale == "" {
		template.Locale = "en"
	}

	template.ID = uuid.New().String()
	template.OrganizationID = &orgID
	now := time.Now()
	if template.CreatedAt.IsZero() {
		template.CreatedAt = now
	}
	if template.UpdatedAt.IsZero() {
		template.UpdatedAt = now
	}

	_, err := q.Exec(ctx, `
		INSERT INTO email_template (id, organization_id, name, locale, subject, content, is_system, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`,
		template.ID,
		orgID,
		template.Name,
		template.Locale,
		template.Subject,
		template.Content,
		template.IsSystem,
		template.CreatedAt,
		template.UpdatedAt,
	)
	return err
}

// UpdateEmailTemplate changes the subject and the content of a template,
// pgx.ErrNoRows if the organization has no such template.
func (q *EmailTemplateQueries) UpdateEmailTemplate(ctx context.Context, orgID, id string, template *models.EmailTemplate) error {
	template.UpdatedAt = time.Now()

	return changeOne(ctx, q.Pool, `
		UPDATE email_template
		SET subject = $3, content = $4, updated_at = $5
		WHERE id = $1 AND organization_id = $2 AND is_system = FALSE
	`, id, orgID, template.Subject, template.Content, template.UpdatedAt)
}

// DeleteEmailTemplate deletes a template, pgx.ErrNoRows if the organization has no such template.
func (q *EmailTemplateQueries) DeleteEmailTemplate(ctx context.Context, orgID, id string) error {
	return changeOne(ctx, q.Pool, `DELETE FROM email_template WHERE id = $1 AND organization_id = $2 AND is_system = FALSE`, id, orgID)
}

// GetEmailTemplateByID retrieves a template of the organization or a system one by ID, pgx.ErrNoRows if there is none.
func (q *EmailTemplateQueries) GetEmailTemplateByID(ctx context.Context, orgID, id string) (*models.EmailTemplate, error) {
	return scanEmailTemplate(q.QueryRow(ctx, `
		SELECT `+emailTemplateColumns+`
		FROM email_template
		WHERE id = $1 AND (organization_id = $2 OR organization_id IS NULL)
	`, id, orgID))
}
