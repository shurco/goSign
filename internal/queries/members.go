package queries

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
)

// AddOrganizationMember adds a member, pgx.ErrNoRows if there is no such organization or it is archived
func (q *OrganizationQueries) AddOrganizationMember(ctx context.Context, orgID, userID string, role models.OrganizationRole) error {
	return changeOne(ctx, q.Pool, `
		INSERT INTO organization_member (organization_id, user_id, role)
		SELECT id, $2, $3 FROM organization WHERE id = $1 AND archived_at IS NULL
	`, orgID, userID, role)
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

var (
	// ErrLastOwner means that the organization would be left without an owner.
	ErrLastOwner = errors.New("queries: the last owner of the organization")
	// ErrMemberForbidden means that MemberChange.Allowed has refused the change.
	ErrMemberForbidden = errors.New("queries: the member may not be changed")
)

// MemberChange tells who changes which member. Allowed gets the role of who does it, empty if
// they are not in the organization any more, and the member as they are at that moment.
type MemberChange struct {
	ActorID  string
	MemberID string
	Allowed  func(actor models.OrganizationRole, member models.OrganizationMember) bool
}

// UpdateOrganizationMember gives the member another role. It gives pgx.ErrNoRows, ErrMemberForbidden,
// ErrLastOwner or ErrPersonalOrganization.
func (q *OrganizationQueries) UpdateOrganizationMember(ctx context.Context, orgID string, change MemberChange, role models.OrganizationRole) error {
	return q.changeMember(ctx, orgID, change, role == models.OrganizationRoleOwner,
		`UPDATE organization_member SET role = $3 WHERE organization_id = $1 AND id = $2`, role)
}

// RemoveOrganizationMember removes the member with the same errors as UpdateOrganizationMember.
// What the member has made stays in the organization.
func (q *OrganizationQueries) RemoveOrganizationMember(ctx context.Context, orgID string, change MemberChange) error {
	return q.changeMember(ctx, orgID, change, false, `DELETE FROM organization_member WHERE organization_id = $1 AND id = $2`)
}

// changeMember runs the statement with orgID, the id of the member and args if the change is
// allowed. It holds a lock on the organization, so changes of its members go one after another:
// two owners cannot remove each other.
func (q *OrganizationQueries) changeMember(ctx context.Context, orgID string, change MemberChange, staysOwner bool, statement string, args ...any) error {
	// Read committed: the query after the lock must see what the previous change has done.
	return pgx.BeginTxFunc(ctx, q.Pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM organization WHERE id = $1 FOR NO KEY UPDATE`, orgID); err != nil {
			return err
		}

		var (
			member               models.OrganizationMember
			actor                models.OrganizationRole
			personal, otherOwner bool
		)
		err := tx.QueryRow(ctx, `
			SELECT m.id, m.user_id, m.role, COALESCE(a.role, ''), COALESCE(o.personal_user_id = m.user_id, false),
			       EXISTS (SELECT 1 FROM organization_member w
			               JOIN "user" u ON u.id = w.user_id AND u.archived_at IS NULL
			               WHERE w.organization_id = o.id AND w.role = 'owner' AND w.id <> m.id)
			FROM organization_member m
			JOIN organization o ON o.id = m.organization_id AND o.archived_at IS NULL
			LEFT JOIN organization_member a ON a.organization_id = o.id AND a.user_id = $3
			WHERE m.organization_id = $1 AND m.id = $2
		`, orgID, change.MemberID, change.ActorID).Scan(&member.ID, &member.UserID, &member.Role, &actor, &personal, &otherOwner)
		if err != nil {
			return err
		}

		if !change.Allowed(actor, member) {
			return ErrMemberForbidden
		}
		// First, because another owner would not help here.
		if personal && !staysOwner {
			return ErrPersonalOrganization
		}
		if member.Role == models.OrganizationRoleOwner && !staysOwner && !otherOwner {
			return ErrLastOwner
		}
		_, err = tx.Exec(ctx, statement, append([]any{orgID, change.MemberID}, args...)...)
		return err
	})
}
