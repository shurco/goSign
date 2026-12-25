package queries

import (
	"context"
	"time"

	"github.com/shurco/gosign/internal/models"
)

// AddOrganizationMember adds a member to an organization
func (q *OrganizationQueries) AddOrganizationMember(ctx context.Context, member *models.OrganizationMember) error {
	query := `
		INSERT INTO "organization_member" (
			"id", "organization_id", "user_id", "role", "joined_at", "updated_at"
		) VALUES ($1, $2, $3, $4, $5, $6)
	`

	now := time.Now()
	if member.JoinedAt.IsZero() {
		member.JoinedAt = now
	}
	if member.UpdatedAt.IsZero() {
		member.UpdatedAt = now
	}

	_, err := q.Exec(ctx, query,
		member.ID,
		member.OrganizationID,
		member.UserID,
		member.Role,
		member.JoinedAt,
		member.UpdatedAt,
	)

	if err != nil {
		// Error returned to handler for logging with context
		return err

	}
	return nil
}

// GetOrganizationMember retrieves a member by organization and user ID
func (q *OrganizationQueries) GetOrganizationMember(ctx context.Context, orgID, userID string) (*models.OrganizationMember, error) {
	query := `
		SELECT id, organization_id, user_id, role, joined_at, updated_at
		FROM "organization_member"
		WHERE organization_id = $1 AND user_id = $2
	`

	var member models.OrganizationMember
	err := q.QueryRow(ctx, query, orgID, userID).Scan(
		&member.ID,
		&member.OrganizationID,
		&member.UserID,
		&member.Role,
		&member.JoinedAt,
		&member.UpdatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil // Member not found
		}
		// Error returned to handler for logging with context
		return nil, err

	}

	return &member, nil
}

// GetOrganizationMembers retrieves all members of an organization
func (q *OrganizationQueries) GetOrganizationMembers(ctx context.Context, orgID string) ([]models.OrganizationMember, error) {
	query := `
		SELECT om.id, om.organization_id, om.user_id, om.role, om.joined_at, om.updated_at,
		       concat_ws(' ', u.first_name, u.last_name) as user_name,
		       u.email,
		       COALESCE(u.first_name, '') as first_name,
		       COALESCE(u.last_name, '') as last_name
		FROM "organization_member" om
		INNER JOIN "user" u ON om.user_id = u.id
		WHERE om.organization_id = $1
		ORDER BY om.joined_at ASC
	`

	rows, err := q.Query(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []models.OrganizationMember
	for rows.Next() {
		var member models.OrganizationMember
		var userName, userEmail, firstName, lastName string
		err := rows.Scan(
			&member.ID,
			&member.OrganizationID,
			&member.UserID,
			&member.Role,
			&member.JoinedAt,
			&member.UpdatedAt,
			&userName,
			&userEmail,
			&firstName,
			&lastName,
		)
		if err != nil {
			return nil, err
		}
		// Populate extended fields
		member.Email = userEmail
		member.FirstName = firstName
		member.LastName = lastName
		member.UserName = userName
		members = append(members, member)
	}

	return members, rows.Err()
}

// UpdateOrganizationMember updates a member's role
func (q *OrganizationQueries) UpdateOrganizationMember(ctx context.Context, orgID, userID string, role models.OrganizationRole) error {
	query := `
		UPDATE "organization_member"
		SET role = $3, updated_at = $4
		WHERE organization_id = $1 AND user_id = $2
	`

	_, err := q.Exec(ctx, query, orgID, userID, role, time.Now())
	if err != nil {
		// Error returned to handler for logging with context
		return err

	}
	return nil
}

// RemoveOrganizationMember removes a member from an organization
func (q *OrganizationQueries) RemoveOrganizationMember(ctx context.Context, orgID, userID string) error {
	query := `
		DELETE FROM "organization_member"
		WHERE organization_id = $1 AND user_id = $2
	`

	_, err := q.Exec(ctx, query, orgID, userID)
	if err != nil {
		// Error returned to handler for logging with context
		return err

	}
	return nil
}
