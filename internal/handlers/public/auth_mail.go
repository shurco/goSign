package handlers

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/logging"
)

const (
	msgEmailNotConfigured = "Email is not configured. Contact the administrator."

	verificationTokenTTL  = 24 * time.Hour
	passwordResetTokenTTL = time.Hour
	linkInterval          = time.Minute // at most one email of a kind per user
	passwordResetTimeout  = time.Minute
)

// AuthMailer defines interface for account emails
type AuthMailer interface {
	Ready() bool
	SendVerification(email, token string) error
	SendPasswordReset(email, token string) error
}

// The zero mailer is never ready.
var authMailer AuthMailer = &services.AuthMailer{}

// SetAuthMailer sets the mailer for account emails
func SetAuthMailer(m AuthMailer) {
	authMailer = m
}

// sendVerification emails a new verification link to the user.
func sendVerification(ctx context.Context, user *queries.UserRecord) error {
	token, err := queries.DB.CreateEmailVerificationToken(ctx, user.ID, verificationTokenTTL)
	if err != nil {
		return err
	}
	if err := authMailer.SendVerification(user.Email, token); err != nil {
		// Retire the undelivered link, or it would hold back the next one.
		return errors.Join(err, queries.DB.MarkEmailVerificationTokenAsUsed(ctx, token))
	}
	return nil
}

// sending holds "kind:user ID" of the links being sent now.
// ponytail: per process, so N replicas can send N emails at once; use a DB lock if that matters.
var sending sync.Map

// limitLinks calls send unless the user got a link of this kind within linkInterval.
func limitLinks(
	ctx context.Context, kind, userID string,
	hasRecent func(ctx context.Context, userID string, within time.Duration) (bool, error),
	send func() error,
) error {
	key := kind + ":" + userID
	if _, busy := sending.LoadOrStore(key, struct{}{}); busy {
		return nil
	}
	defer sending.Delete(key)

	recent, err := hasRecent(ctx, userID, linkInterval)
	if err != nil || recent {
		return err
	}
	return send()
}

// resendVerification sends a new link unless the user got one within linkInterval.
func resendVerification(ctx context.Context, user *queries.UserRecord) error {
	return limitLinks(ctx, "verification", user.ID, queries.DB.HasRecentEmailVerificationToken, func() error {
		return sendVerification(ctx, user)
	})
}

// sendPasswordReset emails a reset link if the address belongs to a user
// who got none within linkInterval.
// It outlives the request, so it takes nothing from fiber.Ctx.
func sendPasswordReset(email string) {
	ctx, cancel := context.WithTimeout(context.Background(), passwordResetTimeout)
	defer cancel()

	user, err := queries.DB.GetUserByEmail(ctx, email)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			logging.Log.Err(err).Msg("Failed to find user for password reset")
		}
		return
	}

	err = limitLinks(ctx, "reset", user.ID, queries.DB.HasRecentPasswordResetToken, func() error {
		token, err := queries.DB.CreatePasswordResetToken(ctx, user.ID, passwordResetTokenTTL)
		if err != nil {
			return err
		}
		if err := authMailer.SendPasswordReset(user.Email, token); err != nil {
			// Retire the undelivered link, or it would hold back the next one.
			return errors.Join(err, queries.DB.MarkPasswordResetTokenAsUsed(ctx, token))
		}
		logging.Log.Info().Str("user_id", user.ID).Msg("Password reset email sent")
		return nil
	})
	if err != nil {
		logging.Log.Err(err).Str("user_id", user.ID).Msg("Failed to send password reset email")
	}
}
