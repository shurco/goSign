package queries

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/models"
)

// UserByIdentity returns the user that the provider knows as the subject. The error wraps
// pgx.ErrNoRows if nobody is linked to it or the user is archived.
func (q *UserQueries) UserByIdentity(ctx context.Context, issuer, subject string) (*UserRecord, error) {
	var userID string
	err := q.pool.QueryRow(ctx, `SELECT user_id FROM user_identity WHERE issuer = $1 AND subject = $2`, issuer, subject).Scan(&userID)
	if err != nil {
		return nil, fmt.Errorf("failed to find the linked user: %w", err)
	}
	return q.GetUserByID(ctx, userID)
}

// IdentityEmail returns the address under which the user has last signed in through the provider.
// The error wraps pgx.ErrNoRows if the user has no link to it.
func (q *UserQueries) IdentityEmail(ctx context.Context, userID, issuer string) (string, error) {
	var email string
	err := q.pool.QueryRow(ctx, `
		SELECT email FROM user_identity WHERE user_id = $1 AND issuer = $2 ORDER BY created_at DESC LIMIT 1
	`, userID, issuer).Scan(&email)
	if err != nil {
		return "", fmt.Errorf("failed to find the link: %w", err)
	}
	return email, nil
}

// LinkIdentity links the user to the subject of the provider, or keeps the address of a link that
// there is. The provider has proved that the person owns the address of the user. So at the first
// link of an account whose address nobody had confirmed, the password goes: whoever has signed up
// with it may not be this person. The sessions go with it. An account has one subject of an issuer:
// another one with the same address may be another person, and is refused.
// inTx, if not nil, runs in the transaction of the link.
func (q *UserQueries) LinkIdentity(ctx context.Context, userID, issuer, subject, email string, inTx func(tx Querier) error) error {
	return pgx.BeginTxFunc(ctx, q.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// The user is locked first, as for every change of the credentials, see lockForSession.
		var verified bool
		if err := tx.QueryRow(ctx, `SELECT email_verified FROM "user" WHERE id = $1 FOR UPDATE`, userID).Scan(&verified); err != nil {
			return fmt.Errorf("failed to link the user: %w", err)
		}
		if err := insertIdentity(ctx, tx, userID, issuer, subject, email); err != nil {
			return err
		}
		if inTx != nil {
			if err := inTx(tx); err != nil {
				return err
			}
		}
		if verified {
			return nil
		}
		_, err := tx.Exec(ctx, `
			UPDATE "user" SET password = NULL, email_verified = true, email_verified_at = now(), updated_at = now()
			WHERE id = $1
		`, userID)
		if err != nil {
			return fmt.Errorf("failed to confirm the user: %w", err)
		}
		return endSessions(ctx, tx, userID, "")
	})
}

// IdentityUser is a person who signs in through the provider for the first time.
type IdentityUser struct {
	Issuer, Subject     string
	Email               string // the provider has confirmed it
	FirstName, LastName string
	// Organization is the one the user enters with the Role; empty for none.
	Organization string
	Role         models.OrganizationRole
	// NeedsInvitation refuses the user unless an organization invites the address when it is created.
	NeedsInvitation bool
}

// CreateIdentityUser creates the user without a password, with a personal organization, and links
// them to the provider. It gives ErrEmailTaken, and ErrInvitationInvalid if a needed invitation is gone.
// An organization that is gone by now is left out.
func (q *UserQueries) CreateIdentityUser(ctx context.Context, n IdentityUser) (*UserRecord, error) {
	user, err := q.CreateInvitedUser(ctx, n.Email, "", n.FirstName, n.LastName, "", func(ctx context.Context, tx Querier, user *UserRecord) error {
		if n.NeedsInvitation {
			// The lock keeps the invitation from being revoked until the user is there.
			var locked int
			err := tx.QueryRow(ctx, invitedSQL+` LIMIT 1 FOR SHARE OF i`, user.Email).Scan(&locked)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInvitationInvalid
			}
			if err != nil {
				return fmt.Errorf("failed to check the invitation: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE "user" SET email_verified = true, email_verified_at = now() WHERE id = $1`, user.ID); err != nil {
			return fmt.Errorf("failed to confirm the user: %w", err)
		}
		if n.Organization != "" {
			_, err := tx.Exec(ctx, `
				WITH joined AS (
					INSERT INTO organization_member (organization_id, user_id, role)
					SELECT id, $1, $3 FROM organization WHERE id = $2 AND archived_at IS NULL
					RETURNING organization_id, user_id
				)
				UPDATE "user" u SET last_organization_id = j.organization_id FROM joined j WHERE u.id = j.user_id
			`, user.ID, n.Organization, n.Role)
			if err != nil {
				return fmt.Errorf("failed to add the user to the organization: %w", err)
			}
		}
		return insertIdentity(ctx, tx, user.ID, n.Issuer, n.Subject, user.Email)
	})
	if err != nil {
		return nil, err
	}
	user.EmailVerified = true
	return user, nil
}

// insertIdentity refuses a subject that is linked to another user, and a second subject of the issuer
// for the user (a constraint of the table).
func insertIdentity(ctx context.Context, tx Querier, userID, issuer, subject, email string) error {
	tag, err := tx.Exec(ctx, `
		INSERT INTO user_identity (user_id, issuer, subject, email) VALUES ($1, $2, $3, $4)
		ON CONFLICT (issuer, subject) DO UPDATE SET email = EXCLUDED.email WHERE user_identity.user_id = EXCLUDED.user_id
	`, userID, issuer, subject, email)
	if err != nil {
		return fmt.Errorf("failed to store the link: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("failed to store the link: the subject is linked to another user")
	}
	return nil
}

// UnlinkIdentities removes the links to the provider of the user with the email, or of everybody if
// the email is empty, and closes the sessions of those users. It returns how many users had a link.
func (q *UserQueries) UnlinkIdentities(ctx context.Context, email string) (users int, err error) {
	err = q.pool.QueryRow(ctx, `
		WITH gone AS (
			DELETE FROM user_identity i USING "user" u
			WHERE u.id = i.user_id AND ($1 = '' OR `+lowerEmail("u.email")+` = `+lowerEmail("$1")+`)
			RETURNING i.user_id
		), closed AS (
			UPDATE session SET revoked_at = now() WHERE revoked_at IS NULL AND user_id IN (SELECT user_id FROM gone)
		)
		SELECT count(DISTINCT user_id) FROM gone
	`, email).Scan(&users)
	if err != nil {
		return 0, fmt.Errorf("failed to unlink: %w", err)
	}
	return users, nil
}

// invitedSQL selects the invitations of the address $1 that still work. It is a variable because
// inviterMayGive is one.
var invitedSQL = `
	SELECT 1 FROM organization_invitation i JOIN organization o ON o.id = i.organization_id AND o.archived_at IS NULL
	WHERE ` + lowerEmail("i.email") + ` = ` + lowerEmail("$1") + ` AND i.accepted_at IS NULL AND i.expires_at > now() AND ` + inviterMayGive

// HasOpenInvitation tells whether an organization invites the address, see inviterMayGive.
func (q *OrganizationQueries) HasOpenInvitation(ctx context.Context, email string) (bool, error) {
	var found bool
	err := q.QueryRow(ctx, `SELECT EXISTS (`+invitedSQL+`)`, email).Scan(&found)
	return found, err
}
