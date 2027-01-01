package queries

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// UpdatePassword changes the password for the session of a request and ends the other sessions of the
// user, see changeCredentials.
func (q *UserQueries) UpdatePassword(ctx context.Context, userID, sessionID, hashedPassword string) error {
	return q.changeCredentials(ctx, userID, sessionID, `password = $2`, hashedPassword)
}

// changeCredentials changes the user and, in the same transaction, ends their other sessions, their
// unused reset links and their change of email: none of them must undo the change.
// The error wraps pgx.ErrNoRows if sessionID, the session of the request, has ended meanwhile, for
// example by a change of the password somewhere else.
// set goes into the query as is, so it must be a constant.
func (q *UserQueries) changeCredentials(ctx context.Context, userID, sessionID, set string, args ...any) error {
	return pgx.BeginTxFunc(ctx, q.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if err := lockForSession(ctx, tx, userID, sessionID); err != nil {
			return fmt.Errorf("failed to change user: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE "user" SET `+set+`, updated_at = NOW() WHERE id = $1`, append([]any{userID}, args...)...); err != nil {
			return fmt.Errorf("failed to change user: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE password_reset_token SET used_at = NOW() WHERE user_id = $1 AND used_at IS NULL`, userID); err != nil {
			return fmt.Errorf("failed to use up the reset links: %w", err)
		}
		return endSessions(ctx, tx, userID, sessionID)
	})
}

// lockForSession locks the user until the transaction ends and gives pgx.ErrNoRows if the session
// is not one that works. Every change of the credentials and every sign-in locks the user first, so
// they run one after another.
func lockForSession(ctx context.Context, tx pgx.Tx, userID, sessionID string) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM "user" WHERE id = $1 FOR UPDATE`, userID); err != nil {
		return err
	}
	// A statement of its own: it sees what was committed while the one before waited for the lock.
	var found bool
	return tx.QueryRow(ctx, `SELECT true FROM session s JOIN "user" u ON `+liveSession+` WHERE s.id = $2 AND s.user_id = $1`, userID, sessionID).Scan(&found)
}

// endSessions ends the sessions of the user except keep, and their change of email. The caller has
// locked the user: a statement that starts after that sees every session there is.
func endSessions(ctx context.Context, tx pgx.Tx, userID, keep string) error {
	if _, err := tx.Exec(ctx, `UPDATE email_verification_token SET used_at = NOW() WHERE user_id = $1 AND new_email IS NOT NULL AND used_at IS NULL`, userID); err != nil {
		return fmt.Errorf("failed to end the change of email: %w", err)
	}
	return RevokeSessions(ctx, tx, userID, keep)
}

// ResetPassword changes the password of the user the token was sent to and ends all their
// sessions. All unused tokens of the user are used up in the same statement: the other links in
// the mailbox must not change the new password, and of parallel requests only one does it.
// It also forgets where the user signed in from: somebody with the old password may have been there.
// The user is locked before the links, in the same order as in changeCredentials.
// The error wraps pgx.ErrNoRows if the token is unknown, used or expired.
func (q *UserQueries) ResetPassword(ctx context.Context, token, hashedPassword string) (userID string, err error) {
	err = pgx.BeginTxFunc(ctx, q.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			WITH target AS (
				SELECT u.id
				FROM "user" u
				JOIN password_reset_token t ON t.user_id = u.id
				WHERE t.token = $1 AND t.used_at IS NULL AND t.expires_at > $3
				FOR UPDATE OF u
			), used AS (
				UPDATE password_reset_token
				SET used_at = NOW()
				WHERE used_at IS NULL AND user_id = (SELECT id FROM target)
				RETURNING user_id, token
			)
			UPDATE "user"
			SET password = $2, updated_at = NOW(), current_sign_in_ip = NULL, last_sign_in_ip = NULL
			WHERE id = (SELECT user_id FROM used WHERE token = $1)
			RETURNING id
		`, hashToken(token), hashedPassword, time.Now().UTC()).Scan(&userID)
		if err != nil {
			return err
		}
		return endSessions(ctx, tx, userID, "")
	})
	if err != nil {
		return "", fmt.Errorf("failed to reset password: %w", err)
	}
	return userID, nil
}

// CreatePasswordResetToken creates a password reset token. The database keeps only its hash.
func (q *UserQueries) CreatePasswordResetToken(ctx context.Context, userID string, expiresIn time.Duration) (string, error) {
	token := generateSecureToken()
	expiresAt := time.Now().UTC().Add(expiresIn)
	_, err := q.pool.Exec(ctx, `
		INSERT INTO password_reset_token (user_id, token, expires_at, created_at)
		VALUES ($1, $2, $3, NOW())
	`, userID, hashToken(token), expiresAt)
	if err != nil {
		return "", fmt.Errorf("failed to create password reset token: %w", err)
	}

	return token, nil
}

// ValidatePasswordResetToken validates and returns userID for a password reset token
func (q *UserQueries) ValidatePasswordResetToken(ctx context.Context, token string) (string, error) {
	var userID string
	var expiresAt time.Time
	var usedAt *time.Time

	err := q.pool.QueryRow(ctx, `
		SELECT user_id, expires_at, used_at
		FROM password_reset_token
		WHERE token = $1
	`, hashToken(token)).Scan(&userID, &expiresAt, &usedAt)
	if err != nil {
		return "", fmt.Errorf("invalid or expired token: %w", err)
	}

	if usedAt != nil {
		return "", fmt.Errorf("token already used")
	}

	if time.Now().After(expiresAt) {
		return "", fmt.Errorf("token expired")
	}

	return userID, nil
}

// MarkPasswordResetTokenAsUsed marks token as used
func (q *UserQueries) MarkPasswordResetTokenAsUsed(ctx context.Context, token string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE password_reset_token
		SET used_at = NOW()
		WHERE token = $1
	`, hashToken(token))
	if err != nil {
		return fmt.Errorf("failed to mark token as used: %w", err)
	}
	return nil
}

// GetOTPSecret returns the secret for the codes of the user, empty if 2FA was never enabled. It is
// not a part of UserRecord: a secret that cannot be read must not stop anything but a code.
func (q *UserQueries) GetOTPSecret(ctx context.Context, userID string) (string, error) {
	var stored string
	err := q.pool.QueryRow(ctx, `
		SELECT COALESCE(otp_secret->>'secret', '') FROM "user" WHERE id = $1 AND archived_at IS NULL
	`, userID).Scan(&stored)
	if err != nil {
		return "", fmt.Errorf("failed to get 2FA secret: %w", err)
	}
	return openSecret("user", userID, stored)
}

// Enable2FA enables 2FA for user and ends their other sessions, see changeCredentials.
func (q *UserQueries) Enable2FA(ctx context.Context, userID, sessionID, secret string) error {
	stored, err := sealSecret(secret)
	if err != nil {
		return fmt.Errorf("failed to encrypt 2FA secret: %w", err)
	}
	return q.changeCredentials(ctx, userID, sessionID, `otp_secret = jsonb_build_object('secret', $2::text), otp_enabled = true`, stored)
}

// Disable2FA disables 2FA for user and ends their other sessions, see changeCredentials.
func (q *UserQueries) Disable2FA(ctx context.Context, userID, sessionID string) error {
	return q.changeCredentials(ctx, userID, sessionID, `otp_secret = '{}'::jsonb, otp_enabled = false, consumed_timestep = NULL`)
}
