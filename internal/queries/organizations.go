package queries

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
)

// OrganizationQueries handles organization-related database operations
type OrganizationQueries struct {
	*pgxpool.Pool
}

// NewOrganizationQueries creates a new OrganizationQueries instance
func NewOrganizationQueries(pool *pgxpool.Pool) *OrganizationQueries {
	return &OrganizationQueries{
		Pool: pool,
	}
}

// CreateOrganization creates a new organization and makes the user its owner
func (q *OrganizationQueries) CreateOrganization(ctx context.Context, org *models.Organization, ownerID string) error {
	query := `
		WITH org AS (
			INSERT INTO "organization" (
				"id", "name", "description", "created_at", "updated_at"
			) VALUES ($1, $2, $3, $4, $5)
			RETURNING id
		)
		INSERT INTO "organization_member" ("organization_id", "user_id", "role")
		SELECT id, $6, 'owner' FROM org
	`

	now := time.Now()
	if org.CreatedAt.IsZero() {
		org.CreatedAt = now
	}
	if org.UpdatedAt.IsZero() {
		org.UpdatedAt = now
	}

	_, err := q.Exec(ctx, query,
		org.ID,
		org.Name,
		org.Description,
		org.CreatedAt,
		org.UpdatedAt,
		ownerID,
	)

	return err
}

// GetOrganization retrieves an organization by ID
func (q *OrganizationQueries) GetOrganization(ctx context.Context, id string) (*models.Organization, error) {
	query := `
		SELECT id, name, COALESCE(description, ''), created_at, updated_at
		FROM "organization"
		WHERE id = $1
	`

	var org models.Organization
	err := q.QueryRow(ctx, query, id).Scan(
		&org.ID,
		&org.Name,
		&org.Description,
		&org.CreatedAt,
		&org.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// PersonalOrganization returns the id of the personal organization of the user
func (q *OrganizationQueries) PersonalOrganization(ctx context.Context, userID string) (string, error) {
	var id string
	err := q.QueryRow(ctx, `SELECT id FROM "organization" WHERE personal_user_id = $1`, userID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("failed to get personal organization: %w", err)
	}
	return id, nil
}

// GetUserOrganizations retrieves all organizations where the user is a member
func (q *OrganizationQueries) GetUserOrganizations(ctx context.Context, userID string) ([]models.Organization, error) {
	query := `
		SELECT DISTINCT o.id, o.name, COALESCE(o.description, ''), o.created_at, o.updated_at
		FROM "organization" o
		INNER JOIN "organization_member" om ON o.id = om.organization_id
		WHERE om.user_id = $1
		ORDER BY o.created_at DESC
	`

	rows, err := q.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var organizations []models.Organization
	for rows.Next() {
		var org models.Organization
		err := rows.Scan(
			&org.ID,
			&org.Name,
			&org.Description,
			&org.CreatedAt,
			&org.UpdatedAt,
		)
		if err != nil {
			// Error returned to handler for logging with context
			return nil, err
		}
		organizations = append(organizations, org)
	}

	if err := rows.Err(); err != nil {
		// Error returned to handler for logging with context
		return nil, err

	}

	return organizations, nil
}

// UpdateOrganization updates an organization
func (q *OrganizationQueries) UpdateOrganization(ctx context.Context, id string, name, description string) error {
	query := `
		UPDATE "organization"
		SET name = $2, description = $3, updated_at = $4
		WHERE id = $1
	`

	_, err := q.Exec(ctx, query, id, name, description, time.Now())
	if err != nil {
		// Error returned to handler for logging with context
		return err

	}
	return nil
}

// UpdateOrganizationLocale updates the locale of an organization
func (q *OrganizationQueries) UpdateOrganizationLocale(ctx context.Context, orgID, locale string) error {
	_, err := q.Exec(ctx, `UPDATE "organization" SET locale = $2 WHERE id = $1`, orgID, locale)
	if err != nil {
		return fmt.Errorf("failed to update organization locale: %w", err)
	}
	return nil
}

// DeleteOrganization deletes an organization (soft delete by setting deleted_at)
func (q *OrganizationQueries) DeleteOrganization(ctx context.Context, id string) error {
	query := `
		UPDATE "organization"
		SET updated_at = $2
		WHERE id = $1
	`

	_, err := q.Exec(ctx, query, id, time.Now())
	if err != nil {
		// Error returned to handler for logging with context
		return err

	}
	return nil
}
