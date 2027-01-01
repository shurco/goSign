package handlers

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/security/password"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// ForgotPassword handles password reset request
func ForgotPassword(c fiber.Ctx) error {
	request := &models.ForgotPassword{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	ctx := c.Context()

	if err := mail.Require(ctx); err != nil {
		return err
	}

	if err := resetsPerAddress.Take(c, middleware.EmailKey(request.Email)); err != nil {
		return err
	}

	// The job looks for the user, so that the response time does not reveal if there is one.
	if err := jobs.Enqueue(ctx, queries.DB.Pool, jobs.KindPasswordReset, jobs.PasswordReset{Email: request.Email}, time.Time{}); err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "If the email exists, a password reset link has been sent", nil)
}

// ResetPassword handles password reset confirmation. It ends all sessions of the user.
func ResetPassword(c fiber.Ctx) error {
	request := &models.ResetPassword{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	if err := webutil.CheckNewPassword(request.NewPassword); err != nil {
		return err
	}

	ctx := c.Context()

	// A bad link must not cost a bcrypt hash.
	if _, err := queries.DB.ValidatePasswordResetToken(ctx, request.Token); err != nil {
		return errLinkInvalid
	}

	hashedPassword, err := password.GeneratePassword(request.NewPassword)
	if err != nil {
		logging.Log.Err(err).Msg("Failed to hash password")
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	userID, err := queries.DB.ResetPassword(ctx, request.Token, hashedPassword)
	if errors.Is(err, pgx.ErrNoRows) {
		return errLinkInvalid
	}
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	logging.Log.Info().Str("user_id", userID).Msg("Password reset successfully")
	forgetFailures(c, userID)

	return webutil.Response(c, fiber.StatusOK, "Password reset successfully", nil)
}
