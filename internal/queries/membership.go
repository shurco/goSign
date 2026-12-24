package queries

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
)

// MembershipQueries reads what a user may do in an organization.
type MembershipQueries struct {
	*pgxpool.Pool
}

// Membership is a user in an organization.
type Membership struct {
	Role           models.OrganizationRole
	ServerAdmin    bool
	SessionVersion int
}

// Resolve returns the membership of the user in the organization. It wraps pgx.ErrNoRows if
// there is none, or if the user or the organization is archived.
func (q *MembershipQueries) Resolve(ctx context.Context, orgID, userID string) (Membership, error) {
	var m Membership
	err := q.QueryRow(ctx, `
		SELECT m.role, u.role = $3, u.session_version
		FROM organization_member m
		JOIN organization o ON o.id = m.organization_id AND o.archived_at IS NULL
		JOIN "user" u ON u.id = m.user_id AND u.archived_at IS NULL
		WHERE m.organization_id = $1 AND m.user_id = $2
	`, orgID, userID, models.UserRoleAdmin).Scan(&m.Role, &m.ServerAdmin, &m.SessionVersion)
	if err != nil {
		return Membership{}, fmt.Errorf("queries: resolve membership: %w", err)
	}
	return m, nil
}
