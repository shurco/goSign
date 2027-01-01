package queries

import (
	"context"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/internal/twofactor"
)

// The methods that take inTx call it last, in the transaction of the change, to put the email about
// it into the queue: an error of it undoes everything.

// recoveryHash is what the database keeps of a recovery code. The hash has the key of the server, so
// that a copy of the database alone does not let anybody try codes.
func recoveryHash(code string) string {
	return hex.EncodeToString(secrets.MAC("recovery code", []byte(code)))
}

// GetOTPSecret returns the secret for the codes of the user, empty if 2FA was never enabled. It is
// not a part of UserRecord: a secret that cannot be read must not stop anything but a code.
func (q *UserQueries) GetOTPSecret(ctx context.Context, userID string) (string, error) {
	var stored string
	err := q.pool.QueryRow(ctx, `SELECT otp_secret FROM "user" WHERE id = $1 AND archived_at IS NULL`, userID).Scan(&stored)
	if err != nil {
		return "", fmt.Errorf("failed to get 2FA secret: %w", err)
	}
	return openSecret("user", userID, stored)
}

// UseOTPStep takes the code of the time step: false if it or a later one has been taken already, or
// 2FA is off. Of parallel requests with one code only one gets true.
func (q *UserQueries) UseOTPStep(ctx context.Context, userID string, step int64) (bool, error) {
	tag, err := q.pool.Exec(ctx, `
		UPDATE "user" SET otp_last_step = $2
		WHERE id = $1 AND otp_enabled AND (otp_last_step IS NULL OR otp_last_step < $2)
	`, userID, step)
	if err != nil {
		return false, fmt.Errorf("failed to use the code: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Enable2FA enables 2FA for user with the recovery codes, and ends their other sessions, see
// changeCredentials. step is the one of the code that has confirmed the secret.
func (q *UserQueries) Enable2FA(ctx context.Context, userID, sessionID, secret string, step int64, codes []string, inTx func(Querier) error) error {
	stored, err := sealSecret(secret)
	if err != nil {
		return fmt.Errorf("failed to encrypt 2FA secret: %w", err)
	}
	return q.changeCredentials(ctx, userID, sessionID, func(tx pgx.Tx) error {
		if err := replaceRecoveryCodes(ctx, tx, userID, codes); err != nil {
			return err
		}
		return inTx(tx)
	}, `otp_secret = $2, otp_enabled = true, otp_last_step = $3`, stored, step)
}

// Disable2FA disables 2FA for user, forgets the recovery codes and ends their other sessions, see
// changeCredentials.
func (q *UserQueries) Disable2FA(ctx context.Context, userID, sessionID string, inTx func(Querier) error) error {
	return q.changeCredentials(ctx, userID, sessionID, func(tx pgx.Tx) error {
		if err := replaceRecoveryCodes(ctx, tx, userID, nil); err != nil {
			return err
		}
		return inTx(tx)
	}, `otp_secret = '', otp_enabled = false, otp_last_step = NULL`)
}

// ReplaceRecoveryCodes gives the user another set of codes; the ones before stop working. The error
// wraps pgx.ErrNoRows if the session has ended meanwhile, see changeCredentials.
func (q *UserQueries) ReplaceRecoveryCodes(ctx context.Context, userID, sessionID string, codes []string, inTx func(Querier) error) error {
	return pgx.BeginTxFunc(ctx, q.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if err := lockForSession(ctx, tx, userID, sessionID); err != nil {
			return fmt.Errorf("failed to replace the recovery codes: %w", err)
		}
		if err := replaceRecoveryCodes(ctx, tx, userID, codes); err != nil {
			return err
		}
		return inTx(tx)
	})
}

// replaceRecoveryCodes runs in a transaction that has locked the user.
func replaceRecoveryCodes(ctx context.Context, tx pgx.Tx, userID string, codes []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM recovery_code WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("failed to delete the recovery codes: %w", err)
	}
	hashes := make([]string, len(codes))
	for i, code := range codes {
		hashes[i] = recoveryHash(twofactor.Normalize(code))
	}
	if _, err := tx.Exec(ctx, `INSERT INTO recovery_code (user_id, code_hash) SELECT $1::uuid, unnest($2::text[])`, userID, hashes); err != nil {
		return fmt.Errorf("failed to store the recovery codes: %w", err)
	}
	return nil
}

// UseRecoveryCode uses the code up: false if the user has no such code, it was used or 2FA is off.
// Of parallel requests with one code only one gets true.
func (q *UserQueries) UseRecoveryCode(ctx context.Context, userID, code string, inTx func(Querier) error) (used bool, err error) {
	err = pgx.BeginTxFunc(ctx, q.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// A second request waits for the row and then finds it used.
		tag, err := tx.Exec(ctx, `
			UPDATE recovery_code r SET used_at = now()
			FROM "user" u
			WHERE r.user_id = $1 AND r.code_hash = $2 AND r.used_at IS NULL AND u.id = r.user_id AND u.otp_enabled
		`, userID, recoveryHash(twofactor.Normalize(code)))
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		used = true
		return inTx(tx)
	})
	if err != nil {
		return false, fmt.Errorf("failed to use a recovery code: %w", err)
	}
	return used, nil
}

// ResetTwoFactor turns 2FA off for the user with the address, whoever has lost the phone and the
// recovery codes, and ends all their sessions. The error wraps pgx.ErrNoRows if no user with this
// address has 2FA on.
func (q *UserQueries) ResetTwoFactor(ctx context.Context, email string, inTx func(tx Querier, userID string) error) error {
	return pgx.BeginTxFunc(ctx, q.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		var userID string
		// The update locks the user, see lockForSession.
		err := tx.QueryRow(ctx, `
			UPDATE "user" SET otp_secret = '', otp_enabled = false, otp_last_step = NULL, updated_at = NOW()
			WHERE `+lowerEmail("email")+` = `+lowerEmail("$1")+` AND archived_at IS NULL AND otp_enabled
			RETURNING id
		`, email).Scan(&userID)
		if err != nil {
			return fmt.Errorf("failed to reset 2FA: %w", err)
		}
		if err := replaceRecoveryCodes(ctx, tx, userID, nil); err != nil {
			return err
		}
		if err := endSessions(ctx, tx, userID, ""); err != nil {
			return err
		}
		return inTx(tx, userID)
	})
}
