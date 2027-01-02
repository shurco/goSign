package queries

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/models"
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

const organizationColumns = `id, name, COALESCE(description, ''), locale, personal_user_id IS NOT NULL, created_at, updated_at`

func scanOrganization(row pgx.Row) (*models.Organization, error) {
	var org models.Organization
	err := row.Scan(&org.ID, &org.Name, &org.Description, &org.Locale, &org.Personal, &org.CreatedAt, &org.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// CreateOrganization stores the organization and makes the user its owner in one statement. It
// fills the other fields of the model.
func (q *OrganizationQueries) CreateOrganization(ctx context.Context, org *models.Organization, ownerID string) error {
	created, err := scanOrganization(q.QueryRow(ctx, `
		WITH org AS (
			INSERT INTO organization (id, name, description) VALUES ($1, $2, $3)
			RETURNING *
		), owner AS (
			INSERT INTO organization_member (organization_id, user_id, role)
			SELECT id, $4, 'owner' FROM org
		)
		SELECT `+organizationColumns+` FROM org
	`, org.ID, org.Name, org.Description, ownerID))
	if err != nil {
		return err
	}
	*org = *created
	return nil
}

// GetOrganization returns the organization, nil if there is none or it is archived
func (q *OrganizationQueries) GetOrganization(ctx context.Context, orgID string) (*models.Organization, error) {
	org, err := scanOrganization(q.QueryRow(ctx, `
		SELECT `+organizationColumns+`
		FROM organization
		WHERE id = $1 AND archived_at IS NULL
	`, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return org, err
}

// GetSender returns the organization that sends an email, also an archived one: a finished document
// goes to its signers all the same. It gives pgx.ErrNoRows if there is none.
func (q *OrganizationQueries) GetSender(ctx context.Context, orgID string) (*models.Organization, error) {
	return scanOrganization(q.QueryRow(ctx, `SELECT `+organizationColumns+` FROM organization WHERE id = $1`, orgID))
}

// GetUserOrganizations returns the organizations where the user is a member. The one with
// orgID is marked as the current one.
func (q *OrganizationQueries) GetUserOrganizations(ctx context.Context, orgID, userID string) ([]models.UserOrganization, error) {
	rows, err := q.Query(ctx, `
		SELECT o.id, o.name, COALESCE(o.description, ''), m.role, COALESCE(o.personal_user_id = m.user_id, false),
		       (SELECT count(*) FROM organization_member c WHERE c.organization_id = o.id),
		       o.id = $1, o.created_at
		FROM organization_member m
		JOIN organization o ON o.id = m.organization_id AND o.archived_at IS NULL
		WHERE m.user_id = $2
		ORDER BY o.created_at DESC
	`, orgID, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[models.UserOrganization])
}

// UpdateOrganization changes the fields of the organization that are not nil and returns it. It
// gives pgx.ErrNoRows if there is none.
func (q *OrganizationQueries) UpdateOrganization(ctx context.Context, orgID string, change models.UpdateOrganization) (*models.Organization, error) {
	return scanOrganization(q.QueryRow(ctx, `
		UPDATE organization
		SET name = COALESCE($2, name), description = COALESCE($3, description), locale = COALESCE($4, locale)
		WHERE id = $1 AND archived_at IS NULL
		RETURNING `+organizationColumns, orgID, change.Name, change.Description, change.Locale))
}

// ErrPersonalOrganization means that a user would lose the personal organization: it is where
// they go when they are not in any other.
var ErrPersonalOrganization = errors.New("queries: the organization is personal")

// ArchiveOrganization closes the organization for its members and keys. The documents stay for
// the signers. It gives ErrPersonalOrganization or, if there is no such organization, pgx.ErrNoRows.
func (q *OrganizationQueries) ArchiveOrganization(ctx context.Context, orgID string) error {
	org, err := q.GetOrganization(ctx, orgID)
	if err != nil {
		return err
	}
	if org != nil && org.Personal {
		return ErrPersonalOrganization
	}
	return changeOne(ctx, q.Pool, `UPDATE organization SET archived_at = now() WHERE id = $1 AND archived_at IS NULL`, orgID)
}
