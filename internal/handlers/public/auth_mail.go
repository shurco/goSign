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
	verificationInterval  = time.Minute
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

// resending holds the IDs of users whose verification email is being sent.
// ponytail: per process, so N replicas can send N emails at once; use a DB lock if that matters.
var resending sync.Map

// resendVerification sends a new link unless the user got one within verificationInterval.
func resendVerification(ctx context.Context, user *queries.UserRecord) error {
	if _, busy := resending.LoadOrStore(user.ID, struct{}{}); busy {
		return nil
	}
	defer resending.Delete(user.ID)

	recent, err := queries.DB.HasRecentEmailVerificationToken(ctx, user.ID, verificationInterval)
	if err != nil || recent {
		return err
	}
	return sendVerification(ctx, user)
}

// sendPasswordReset emails a reset link if the address belongs to a user.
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

	token, err := queries.DB.CreatePasswordResetToken(ctx, user.ID, passwordResetTokenTTL)
	if err != nil {
		logging.Log.Err(err).Msg("Failed to create password reset token")
		return
	}

	if err := authMailer.SendPasswordReset(user.Email, token); err != nil {
		logging.Log.Err(err).Str("user_id", user.ID).Msg("Failed to send password reset email")
		return
	}
	logging.Log.Info().Str("user_id", user.ID).Msg("Password reset email sent")
}
