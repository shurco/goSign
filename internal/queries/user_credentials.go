package queries

import (
	"context"
	"fmt"
	"time"
)

// UpdatePassword changes the password and ends all sessions of the user, see endSessions. The
// unused reset links are used up in the same statement: they must not undo the change.
func (q *UserQueries) UpdatePassword(ctx context.Context, userID, hashedPassword string, sessionVersion int) (int, error) {
	var version int
	err := q.pool.QueryRow(ctx, `
		WITH changed AS (
			UPDATE "user"
			SET password = $3, session_version = session_version + 1, updated_at = NOW()
			WHERE id = $1 AND session_version = $2
			RETURNING id, session_version
		), used AS (
			UPDATE password_reset_token
			SET used_at = NOW()
			WHERE used_at IS NULL AND user_id = (SELECT id FROM changed)
		)
		SELECT session_version FROM changed
	`, userID, sessionVersion, hashedPassword).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("failed to update password: %w", err)
	}
	return version, nil
}

// endSessions changes the user and ends all their sessions in one statement. It returns the new
// session version, for the tokens of the request that made the change.
// The error wraps pgx.ErrNoRows if sessionVersion, which was read when the user proved who they
// are, is no longer the current one: somebody has changed the password meanwhile.
// set goes into the query as is, so it must be a constant.
func (q *UserQueries) endSessions(ctx context.Context, set, userID string, sessionVersion int, args ...any) (int, error) {
	var version int
	err := q.pool.QueryRow(ctx, `
		UPDATE "user"
		SET `+set+`, session_version = session_version + 1, updated_at = NOW()
		WHERE id = $1 AND session_version = $2
		RETURNING session_version
	`, append([]any{userID, sessionVersion}, args...)...).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("failed to change user and end sessions: %w", err)
	}
	return version, nil
}

// ResetPassword changes the password of the user the token was sent to and ends all their
// sessions. All unused tokens of the user are used up in the same statement: the other links in
// the mailbox must not change the new password, and of parallel requests only one does it.
// The user is locked before the links, in the same order as in UpdatePassword.
// The error wraps pgx.ErrNoRows if the token is unknown, used or expired.
func (q *UserQueries) ResetPassword(ctx context.Context, token, hashedPassword string) (userID string, err error) {
	err = q.pool.QueryRow(ctx, `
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
		SET password = $2, session_version = session_version + 1, updated_at = NOW()
		WHERE id = (SELECT user_id FROM used WHERE token = $1)
		RETURNING id
	`, hashToken(token), hashedPassword, time.Now().UTC()).Scan(&userID) // expires_at has no time zone
	if err != nil {
		return "", fmt.Errorf("failed to reset password: %w", err)
	}
	return userID, nil
}

// CreatePasswordResetToken creates a password reset token. The database keeps only its hash.
func (q *UserQueries) CreatePasswordResetToken(ctx context.Context, userID string, expiresIn time.Duration) (string, error) {
	token, err := generateSecureToken(32)
	if err != nil {
		return "", fmt.Errorf("failed to generate token: %w", err)
	}

	expiresAt := time.Now().UTC().Add(expiresIn) // the column has no time zone
	_, err = q.pool.Exec(ctx, `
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

// HasRecentPasswordResetToken reports whether the user got an unused token within the given time
func (q *UserQueries) HasRecentPasswordResetToken(ctx context.Context, userID string, within time.Duration) (bool, error) {
	return q.hasRecentToken(ctx, "password_reset_token", userID, within)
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

// Enable2FA enables 2FA for user and ends all their sessions, see endSessions.
func (q *UserQueries) Enable2FA(ctx context.Context, userID, secret string, sessionVersion int) (int, error) {
	stored, err := sealSecret(secret)
	if err != nil {
		return 0, fmt.Errorf("failed to encrypt 2FA secret: %w", err)
	}
	return q.endSessions(ctx, `otp_secret = jsonb_build_object('secret', $3::text), otp_enabled = true`, userID, sessionVersion, stored)
}

// Disable2FA disables 2FA for user and ends all their sessions, see endSessions.
func (q *UserQueries) Disable2FA(ctx context.Context, userID string, sessionVersion int) (int, error) {
	return q.endSessions(ctx, `otp_secret = '{}'::jsonb, otp_enabled = false, consumed_timestep = NULL`, userID, sessionVersion)
}
