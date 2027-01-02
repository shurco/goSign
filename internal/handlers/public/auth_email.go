package handlers

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// VerifyEmail handles email verification
func VerifyEmail(c fiber.Ctx) error {
	request := &models.EmailLink{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}

	ctx := c.Context()

	userID, err := queries.DB.ValidateEmailVerificationToken(ctx, request.Token)
	if err != nil {
		return errLinkInvalid
	}

	// Mark email as verified
	if err := queries.DB.MarkEmailAsVerified(ctx, userID); err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	// Mark token as used
	if err := queries.DB.MarkEmailVerificationTokenAsUsed(ctx, request.Token); err != nil {
		logging.Log.Err(err).Msg("Failed to mark token as used")
	}

	logging.Log.Info().Str("user_id", userID).Msg("Email verified successfully")

	return webutil.Response(c, fiber.StatusOK, "Email verified successfully", nil)
}

// ChangeEmail gives the user the address that the link was sent to. It ends all sessions of the
// user and tells the old address. The link is the only proof: it may be opened in another browser.
func ChangeEmail(c fiber.Ctx) error {
	request := &models.EmailLink{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}

	ctx := c.Context()

	var userID string
	err := queries.DB.ChangeEmail(ctx, request.Token, func(tx queries.Querier, before queries.UserRecord) error {
		userID = before.ID
		return jobs.Enqueue(ctx, tx, jobs.KindEmailChanged, jobs.EmailChanged{Email: before.Email, Locale: before.Locale}, time.Time{})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return errLinkInvalid
	case errors.Is(err, queries.ErrEmailTaken):
		return webutil.NewError(fiber.StatusConflict, webutil.CodeEmailTaken, "Another user has this email by now")
	case err != nil:
		return err
	}

	logging.Log.Info().Str("user_id", userID).Msg("Email changed")

	return webutil.Response(c, fiber.StatusOK, "Email changed. Sign in with the new address.", nil)
}
