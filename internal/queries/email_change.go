package queries

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// EmailChangeTTL is how long a change of email waits for its confirmation. The text of the email names
// it too.
const EmailChangeTTL = 24 * time.Hour

const utcNow = `(now() AT TIME ZONE 'UTC')` // expires_at has no time zone

// sameEmailChange is the SQL condition for a repeated request: row t is open and has the address.
var sameEmailChange = `t.used_at IS NULL AND t.expires_at > ` + utcNow + ` AND t.session_version = EXCLUDED.session_version
	AND ` + lowerEmail("t.new_email") + ` = ` + lowerEmail("EXCLUDED.new_email")

// RequestEmailChange stores that the user wants another address, for EmailChangeTTL. It has no link until
// RenewEmailChangeToken makes one. A request for another address takes the place of the one before,
// whose link stops working; a repeated one keeps its id and its link. inTx gets the id and is
// called last: an error of it undoes everything.
// The error wraps pgx.ErrNoRows if sessionVersion is not the current one, see endSessions.
func (q *UserQueries) RequestEmailChange(ctx context.Context, userID, newEmail string, sessionVersion int, inTx func(tx Querier, requestID string) error) error {
	return pgx.BeginFunc(ctx, q.pool, func(tx pgx.Tx) error {
		var requestID string
		// No token has a hash that begins with "unsent".
		err := tx.QueryRow(ctx, `
			INSERT INTO email_verification_token AS t (user_id, new_email, session_version, token, expires_at)
			SELECT id, $2, session_version, 'unsent:' || gen_random_uuid(), `+utcNow+` + $4::interval
			FROM "user" WHERE id = $1 AND session_version = $3 AND archived_at IS NULL
			FOR UPDATE
			ON CONFLICT (user_id) WHERE new_email IS NOT NULL DO UPDATE
			SET id = CASE WHEN `+sameEmailChange+` THEN t.id ELSE EXCLUDED.id END,
			    token = CASE WHEN `+sameEmailChange+` THEN t.token ELSE EXCLUDED.token END,
			    new_email = EXCLUDED.new_email, session_version = EXCLUDED.session_version,
			    expires_at = EXCLUDED.expires_at, used_at = NULL, created_at = now()
			RETURNING t.id
		`, userID, newEmail, sessionVersion, EmailChangeTTL).Scan(&requestID)
		if err != nil {
			return fmt.Errorf("failed to store the change of email: %w", err)
		}
		return inTx(tx, requestID)
	})
}

// EmailChangeLink is what the email to the new address needs.
type EmailChangeLink struct {
	NewEmail string
	Locale   string // of the user
	Token    string

	previousHash string
}

// RenewEmailChangeToken makes a new link for the request. The one before stops working. It gives
// pgx.ErrNoRows if nobody waits for the link any more, or if another user has the address.
func (q *UserQueries) RenewEmailChangeToken(ctx context.Context, requestID string) (*EmailChangeLink, error) {
	token, err := generateSecureToken()
	if err != nil {
		return nil, err
	}
	link := EmailChangeLink{Token: token}
	err = q.pool.QueryRow(ctx, `
		UPDATE email_verification_token t SET token = $2
		FROM "user" u
		WHERE t.id = $1 AND t.new_email IS NOT NULL AND t.used_at IS NULL AND t.expires_at > `+utcNow+`
		  AND u.id = t.user_id AND u.session_version = t.session_version AND u.archived_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM "user" o WHERE `+lowerEmail("o.email")+` = `+lowerEmail("t.new_email")+`)
		RETURNING t.new_email, COALESCE(u.preferred_locale, ''), old.token
	`, requestID, hashToken(token)).Scan(&link.NewEmail, &link.Locale, &link.previousHash)
	if err != nil {
		return nil, fmt.Errorf("failed to renew the link of a change of email: %w", err)
	}
	return &link, nil
}

// UndoEmailChangeToken makes the link before this one work again: the email with this one was not sent.
func (q *UserQueries) UndoEmailChangeToken(ctx context.Context, requestID string, link *EmailChangeLink) error {
	_, err := q.pool.Exec(ctx, `UPDATE email_verification_token SET token = $3 WHERE id = $1 AND token = $2`,
		requestID, hashToken(link.Token), link.previousHash)
	return err
}

// ChangeEmail gives the user the address that the token was sent to and ends all their sessions.
// All other unused links of the user stop working, those for a new password too: they are in the
// mailbox of the old address. inTx gets the user as before the change and is called last: an error
// of it undoes everything.
// It gives ErrEmailTaken if somebody has the address by now. The error wraps pgx.ErrNoRows if the
// token is unknown, used or expired, or if the password was changed after the request.
func (q *UserQueries) ChangeEmail(ctx context.Context, token string, inTx func(tx Querier, before UserRecord) error) error {
	hash := hashToken(token)
	// The queries after the lock need a fresh snapshot.
	return pgx.BeginTxFunc(ctx, q.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// The user is locked before the links, in the same order as in ResetPassword. FOR UPDATE also
		// waits for a link that is being made, so that the last statement finds it.
		var before UserRecord
		err := tx.QueryRow(ctx, `
			SELECT u.id, u.email, COALESCE(u.preferred_locale, ''), u.session_version
			FROM "user" u JOIN email_verification_token t ON t.user_id = u.id
			WHERE t.token = $1 AND t.new_email IS NOT NULL AND u.archived_at IS NULL
			FOR UPDATE OF u
		`, hash).Scan(&before.ID, &before.Email, &before.Locale, &before.SessionVersion)
		if err != nil {
			return fmt.Errorf("failed to find the change of email: %w", err)
		}

		// The link may have been used or replaced while the query above was waiting.
		var newEmail string
		err = tx.QueryRow(ctx, `
			UPDATE email_verification_token SET used_at = NOW()
			WHERE token = $1 AND used_at IS NULL AND expires_at > `+utcNow+` AND session_version = $2
			RETURNING new_email
		`, hash, before.SessionVersion).Scan(&newEmail)
		if err != nil {
			return fmt.Errorf("failed to use the change of email: %w", err)
		}

		_, err = tx.Exec(ctx, `
			WITH resets AS (
				UPDATE password_reset_token SET used_at = NOW() WHERE user_id = $1 AND used_at IS NULL
			), verifications AS (
				UPDATE email_verification_token SET used_at = NOW() WHERE user_id = $1 AND used_at IS NULL
			)
			UPDATE "user"
			SET email = $2, email_verified = true, email_verified_at = NOW(), session_version = session_version + 1, updated_at = NOW()
			WHERE id = $1
		`, before.ID, newEmail)
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == uniqueViolation {
			return ErrEmailTaken
		}
		if err != nil {
			return fmt.Errorf("failed to change the email: %w", err)
		}
		return inTx(tx, before)
	})
}
