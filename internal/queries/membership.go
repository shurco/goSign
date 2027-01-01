package queries

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/models"
)

// MembershipQueries reads what a user may do in an organization.
type MembershipQueries struct {
	*pgxpool.Pool
}

// Membership is a user in an organization.
type Membership struct {
	Role        models.OrganizationRole
	ServerAdmin bool
}

// membershipSQL reads the membership of the user $2 in the organization $1; $3 is the role of an
// administrator of the server. It finds nothing for an archived user or organization.
const membershipSQL = `
	SELECT m.role, u.role = $3
	FROM organization_member m
	JOIN organization o ON o.id = m.organization_id AND o.archived_at IS NULL
	JOIN "user" u ON u.id = m.user_id AND u.archived_at IS NULL`

const ofMember = ` WHERE m.organization_id = $1 AND m.user_id = $2`

// Resolve returns the membership of the user in the organization. It wraps pgx.ErrNoRows if
// there is none, or if the user or the organization is archived.
func (q *MembershipQueries) Resolve(ctx context.Context, orgID, userID string) (Membership, error) {
	return q.membership(ctx, membershipSQL+ofMember, orgID, userID, models.UserRoleAdmin)
}

// ResolveRequest is Resolve for a request of one of the sessions of the user. It also wraps
// pgx.ErrNoRows if that session has ended.
func (q *MembershipQueries) ResolveRequest(ctx context.Context, orgID, userID, sessionID string) (Membership, error) {
	return q.membership(ctx, membershipSQL+` JOIN session s ON s.id = $4 AND `+liveSession+ofMember, orgID, userID, models.UserRoleAdmin, sessionID)
}

func (q *MembershipQueries) membership(ctx context.Context, query string, args ...any) (Membership, error) {
	var m Membership
	if err := q.QueryRow(ctx, query, args...).Scan(&m.Role, &m.ServerAdmin); err != nil {
		return Membership{}, fmt.Errorf("queries: resolve membership: %w", err)
	}
	return m, nil
}
