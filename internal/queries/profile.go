package queries

import (
	"context"
	"fmt"

	"github.com/shurco/firmisto/internal/models"
)

// GetProfile returns the user and the organization as the user sees it, pgx.ErrNoRows if the
// user is not a member of it.
func (q *UserQueries) GetProfile(ctx context.Context, orgID, userID string) (*models.Profile, error) {
	var p models.Profile
	err := q.pool.QueryRow(ctx, `
		SELECT u.id, COALESCE(u.first_name, ''), COALESCE(u.last_name, ''), u.email, COALESCE(u.preferred_locale, ''),
		       o.id, o.name, m.role, COALESCE(o.personal_user_id = m.user_id, false), o.timezone, u.role = $3, u.otp_enabled,
		       COALESCE(u.password, '') <> '',
		       (SELECT count(*) FROM recovery_code r WHERE r.user_id = u.id AND r.used_at IS NULL)
		FROM organization_member m
		JOIN organization o ON o.id = m.organization_id AND o.archived_at IS NULL
		JOIN "user" u ON u.id = m.user_id AND u.archived_at IS NULL
		WHERE m.organization_id = $1 AND m.user_id = $2
	`, orgID, userID, models.UserRoleAdmin).Scan(
		&p.User.ID, &p.User.FirstName, &p.User.LastName, &p.User.Email, &p.User.Locale,
		&p.Organization.ID, &p.Organization.Name, &p.Organization.Role, &p.Organization.Personal, &p.Organization.Timezone, &p.ServerAdmin, &p.User.TwoFactor, &p.User.HasPassword,
		&p.User.RecoveryCodesLeft,
	)
	if err != nil {
		return nil, fmt.Errorf("queries: get profile: %w", err)
	}
	return &p, nil
}

// UpdateProfile changes the fields of the user that are not nil.
func (q *UserQueries) UpdateProfile(ctx context.Context, userID string, change models.UpdateProfile) error {
	return changeOne(ctx, q.pool, `
		UPDATE "user"
		SET first_name = COALESCE($2, first_name), last_name = COALESCE($3, last_name), preferred_locale = COALESCE($4, preferred_locale)
		WHERE id = $1
	`, userID, change.FirstName, change.LastName, change.Locale)
}

// SetLastOrganization makes the organization the one that the user opens after signing in. It
// gives pgx.ErrNoRows if the user is not a member of it or it is archived.
func (q *UserQueries) SetLastOrganization(ctx context.Context, orgID, userID string) error {
	return changeOne(ctx, q.pool, `
		UPDATE "user" u SET last_organization_id = m.organization_id
		FROM organization_member m
		JOIN organization o ON o.id = m.organization_id AND o.archived_at IS NULL
		WHERE u.id = $2 AND m.user_id = u.id AND m.organization_id = $1
	`, orgID, userID)
}
