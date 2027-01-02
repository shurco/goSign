package queries

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/models"
)

var (
	// ErrInvitationInvalid means that the invitation is unknown, used or expired, that its
	// organization is archived or that the inviter may not give its role any more.
	ErrInvitationInvalid = errors.New("queries: the invitation is not valid")
	// ErrInvitationEmailMismatch means that the invitation was sent to another address.
	ErrInvitationEmailMismatch = errors.New("queries: the invitation is for another address")
)

// lowerEmail is the SQL for an address in lower case. Addresses are the same if only the case of
// ASCII letters differs. Unicode has more letters whose lower case is an ASCII one, such as the
// Kelvin sign, and an address with them belongs to somebody else.
func lowerEmail(expr string) string {
	return `lower((` + expr + `)::text COLLATE "C")`
}

// inviterMayGive is the SQL condition for invitation i: who has sent it is still in the organization
// and may give its role, as canGiveRole of the API has it. Without it a member who was removed or
// demoted would come back by an invitation of their own.
const inviterMayGive = `EXISTS (SELECT 1 FROM organization_member g
		JOIN "user" gu ON gu.id = g.user_id AND gu.archived_at IS NULL
		WHERE g.organization_id = i.organization_id AND g.user_id = i.invited_by_id
		  AND (g.role = 'owner' OR g.role = 'admin' AND i.role IN ('member', 'viewer')))`

// openInvitation is the SQL condition for invitation i with the hash $1 of organization o.
const openInvitation = `i.token_hash = $1 AND i.accepted_at IS NULL AND i.expires_at > now()
		AND o.id = i.organization_id AND o.archived_at IS NULL AND ` + inviterMayGive

// CreateOrganizationInvitation stores the invitation and fills its other fields. It has no link
// until RenewInvitationToken makes one. An open invitation for the address is changed, and its link
// works until then, if mayChange allows its role: ErrMemberForbidden if not. One that was accepted
// or has expired is replaced. It gives pgx.ErrNoRows if there is no such organization or it is
// archived. inTx is called last: an error of it undoes everything.
func (q *OrganizationQueries) CreateOrganizationInvitation(ctx context.Context, orgID string, invitation *models.OrganizationInvitation, mayChange func(models.OrganizationRole) bool, inTx func(tx Querier) error) error {
	return q.withMembersLocked(ctx, orgID, func(tx pgx.Tx) error {
		err := allowedInvitation(ctx, tx, mayChange, `
			SELECT role FROM organization_invitation
			WHERE organization_id = $1 AND email = `+lowerEmail("$2")+` AND accepted_at IS NULL AND expires_at > now()
		`, orgID, invitation.Email)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		// No token has a hash that begins with "unsent".
		err = tx.QueryRow(ctx, `
			INSERT INTO organization_invitation AS i (organization_id, email, role, token_hash, expires_at, invited_by_id)
			SELECT id, `+lowerEmail("$2")+`, $3, 'unsent:' || gen_random_uuid(), $4, $5 FROM organization WHERE id = $1 AND archived_at IS NULL
			ON CONFLICT (organization_id, email) DO UPDATE
			SET id = CASE WHEN i.accepted_at IS NULL AND i.expires_at > now() THEN i.id ELSE gen_random_uuid() END,
			    token_hash = CASE WHEN i.accepted_at IS NULL AND i.expires_at > now() THEN i.token_hash ELSE EXCLUDED.token_hash END,
			    role = EXCLUDED.role, expires_at = EXCLUDED.expires_at,
			    invited_by_id = EXCLUDED.invited_by_id, created_at = now(), accepted_at = NULL
			RETURNING id, organization_id, email, created_at
		`, orgID, invitation.Email, invitation.Role, invitation.ExpiresAt, invitation.InvitedByID,
		).Scan(&invitation.ID, &invitation.OrganizationID, &invitation.Email, &invitation.CreatedAt)
		if err != nil {
			return err
		}
		return inTx(tx)
	})
}

// allowedInvitation runs a query for the role of an invitation and asks mayChange about it. It
// gives pgx.ErrNoRows if the query finds none, and ErrMemberForbidden.
func allowedInvitation(ctx context.Context, tx pgx.Tx, mayChange func(models.OrganizationRole) bool, query string, args ...any) error {
	var role models.OrganizationRole
	if err := tx.QueryRow(ctx, query, args...).Scan(&role); err != nil {
		return err
	}
	if !mayChange(role) {
		return ErrMemberForbidden
	}
	return nil
}

// InvitationLink is what the email of an invitation needs.
type InvitationLink struct {
	Email, OrganizationName string
	Locale                  string // of the organization
	Token                   string

	previousHash string
}

// RenewInvitationToken makes a new link for the invitation. The one before stops working. It gives
// ErrInvitationInvalid if the invitation is not open any more.
func (q *OrganizationQueries) RenewInvitationToken(ctx context.Context, invitationID string) (*InvitationLink, error) {
	token := generateSecureToken()
	link := InvitationLink{Token: token}
	err := q.QueryRow(ctx, `
		UPDATE organization_invitation i SET token_hash = $2
		FROM organization o
		WHERE i.id = $1 AND i.accepted_at IS NULL AND i.expires_at > now()
		  AND o.id = i.organization_id AND o.archived_at IS NULL
		RETURNING i.email, o.name, o.locale, old.token_hash
	`, invitationID, hashToken(token)).Scan(&link.Email, &link.OrganizationName, &link.Locale, &link.previousHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvitationInvalid
	}
	return &link, err
}

// UndoInvitationToken makes the link before this one work again: the email with this one was not sent.
func (q *OrganizationQueries) UndoInvitationToken(ctx context.Context, invitationID string, link *InvitationLink) error {
	_, err := q.Exec(ctx, `UPDATE organization_invitation SET token_hash = $3 WHERE id = $1 AND token_hash = $2`,
		invitationID, hashToken(link.Token), link.previousHash)
	return err
}

// GetOrganizationInvitation returns what the holder of the token may see. It gives ErrInvitationInvalid.
func (q *OrganizationQueries) GetOrganizationInvitation(ctx context.Context, token string) (*models.InvitationDetails, error) {
	var details models.InvitationDetails
	err := q.QueryRow(ctx, `
		SELECT i.email, i.role, o.name, concat_ws(' ', NULLIF(u.first_name, ''), NULLIF(u.last_name, '')), i.expires_at
		FROM organization_invitation i, organization o, "user" u
		WHERE `+openInvitation+` AND u.id = i.invited_by_id
	`, hashToken(token)).Scan(&details.Email, &details.Role, &details.OrganizationName, &details.InvitedBy, &details.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvitationInvalid
	}
	if err != nil {
		return nil, err
	}
	return &details, nil
}

// CheckOrganizationInvitation tells whether somebody with the address may accept the invitation. It
// gives ErrInvitationInvalid or ErrInvitationEmailMismatch if not.
func (q *OrganizationQueries) CheckOrganizationInvitation(ctx context.Context, token, email string) error {
	var sameEmail bool
	err := q.QueryRow(ctx, `
		SELECT `+lowerEmail("i.email")+` = `+lowerEmail("$2")+`
		FROM organization_invitation i, organization o
		WHERE `+openInvitation, hashToken(token), email).Scan(&sameEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvitationInvalid
	}
	if err == nil && !sameEmail {
		return ErrInvitationEmailMismatch
	}
	return err
}

// AcceptedInvitation is the organization that a user has entered.
type AcceptedInvitation struct {
	OrganizationID string
	AlreadyMember  bool // the user was in it before and keeps the role
}

// AcceptOrganizationInvitation uses the invitation up and makes the user a member. It gives
// ErrInvitationInvalid or ErrInvitationEmailMismatch.
func (q *OrganizationQueries) AcceptOrganizationInvitation(ctx context.Context, token, userID string) (AcceptedInvitation, error) {
	var accepted AcceptedInvitation
	err := pgx.BeginTxFunc(ctx, q.Pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) (err error) {
		accepted, err = acceptInvitation(ctx, tx, token, userID)
		return err
	})
	return accepted, err
}

// acceptInvitation is AcceptOrganizationInvitation inside a transaction, which must be read
// committed. It has changed nothing if it returns one of the two errors. The organization becomes
// the one that the user opens after signing in, and the email of the user is verified: who has
// the token has read the email.
func acceptInvitation(ctx context.Context, tx pgx.Tx, token, userID string) (AcceptedInvitation, error) {
	var (
		accepted  AcceptedInvitation
		sameEmail bool
		role      models.OrganizationRole
	)
	hash := hashToken(token)

	// The same lock as in changeMember: nobody archives the organization until the member is in it.
	err := tx.QueryRow(ctx, `
		SELECT o.id, `+lowerEmail("i.email")+` = `+lowerEmail("u.email")+`
		FROM organization_invitation i, organization o, "user" u
		WHERE `+openInvitation+` AND u.id = $2 AND u.archived_at IS NULL
		FOR NO KEY UPDATE OF o
	`, hash, userID).Scan(&accepted.OrganizationID, &sameEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return AcceptedInvitation{}, ErrInvitationInvalid
	}
	if err != nil {
		return AcceptedInvitation{}, err
	}
	if !sameEmail {
		return AcceptedInvitation{}, ErrInvitationEmailMismatch
	}

	// The invitation may have been used, revoked or replaced while the query above was waiting, and
	// the inviter removed: this statement sees it, the subquery of the one above may not.
	err = tx.QueryRow(ctx, `
		UPDATE organization_invitation i SET accepted_at = now()
		WHERE i.token_hash = $1 AND i.accepted_at IS NULL AND `+inviterMayGive+`
		RETURNING i.role
	`, hash).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return AcceptedInvitation{}, ErrInvitationInvalid
	}
	if err != nil {
		return AcceptedInvitation{}, err
	}

	added, err := tx.Exec(ctx, `
		INSERT INTO organization_member (organization_id, user_id, role) VALUES ($1, $2, $3)
		ON CONFLICT (organization_id, user_id) DO NOTHING
	`, accepted.OrganizationID, userID, role)
	if err != nil {
		return AcceptedInvitation{}, err
	}
	accepted.AlreadyMember = added.RowsAffected() == 0

	_, err = tx.Exec(ctx, `
		UPDATE "user"
		SET last_organization_id = $1, email_verified = true, email_verified_at = COALESCE(email_verified_at, now())
		WHERE id = $2
	`, accepted.OrganizationID, userID)
	return accepted, err
}

// GetOrganizationInvitations retrieves all pending invitations for an organization
func (q *OrganizationQueries) GetOrganizationInvitations(ctx context.Context, orgID string) ([]models.OrganizationInvitation, error) {
	query := `
		SELECT id, organization_id, email, role, expires_at,
		       invited_by_id, created_at, accepted_at
		FROM "organization_invitation"
		WHERE organization_id = $1 AND accepted_at IS NULL AND expires_at > $2
		ORDER BY created_at DESC
	`

	rows, err := q.Query(ctx, query, orgID, time.Now())
	if err != nil {
		// Error returned to handler for logging with context
		return nil, err

	}
	defer rows.Close()

	var invitations []models.OrganizationInvitation
	for rows.Next() {
		var invitation models.OrganizationInvitation
		err := rows.Scan(
			&invitation.ID,
			&invitation.OrganizationID,
			&invitation.Email,
			&invitation.Role,
			&invitation.ExpiresAt,
			&invitation.InvitedByID,
			&invitation.CreatedAt,
			&invitation.AcceptedAt,
		)
		if err != nil {
			// Error returned to handler for logging with context
			return nil, err
		}
		invitations = append(invitations, invitation)
	}

	if err := rows.Err(); err != nil {
		// Error returned to handler for logging with context
		return nil, err

	}

	return invitations, nil
}

// DeleteOrganizationInvitation revokes an invitation that is not accepted yet, if mayChange allows
// its role. It gives pgx.ErrNoRows if there is none, and ErrMemberForbidden.
func (q *OrganizationQueries) DeleteOrganizationInvitation(ctx context.Context, orgID, invitationID string, mayChange func(models.OrganizationRole) bool) error {
	return q.withMembersLocked(ctx, orgID, func(tx pgx.Tx) error {
		err := allowedInvitation(ctx, tx, mayChange, `
			SELECT role FROM organization_invitation WHERE organization_id = $1 AND id = $2 AND accepted_at IS NULL
		`, orgID, invitationID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM organization_invitation WHERE organization_id = $1 AND id = $2`, orgID, invitationID)
		return err
	})
}
