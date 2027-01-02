package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/session"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/security/password"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Errors that more than one handler answers with.
var (
	errEmailTaken         = webutil.NewError(fiber.StatusBadRequest, webutil.CodeEmailTaken, "User with this email already exists")
	errInvalidCredentials = webutil.NewError(fiber.StatusBadRequest, webutil.CodeInvalidCredentials, "Invalid email or password")
	errInvalid2FACode     = webutil.NewError(fiber.StatusBadRequest, webutil.CodeInvalid2FACode, "Invalid 2FA code")
	errInvalidPassword    = webutil.NewError(fiber.StatusBadRequest, webutil.CodeCurrentPasswordInvalid, "Invalid password")
	errSignInExpired      = webutil.NewError(fiber.StatusBadRequest, webutil.CodeSignInExpired, "Sign in again")
	errLinkInvalid        = webutil.NewError(fiber.StatusBadRequest, webutil.CodeTokenInvalid, "Invalid or expired token")
)

// SignUp handles user registration
func SignUp(c fiber.Ctx) error {
	request := &models.SignUp{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	if err := webutil.CheckNewPassword(request.Password); err != nil {
		return err
	}

	ctx := c.Context()

	// The first user comes with the setup link alone, see Setup.
	hasUsers, err := queries.DB.HasUsers(ctx)
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}
	if !hasUsers {
		return errSetupRequired
	}
	registration, err := queries.DB.Registration(ctx)
	if err != nil {
		return err
	}
	open := registration == queries.RegistrationOpen
	invitation, err := checkInvitation(ctx, request.InvitationToken, request.Email)
	if err != nil {
		logging.Log.Err(err).Msg("Failed to check the invitation")
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}
	invited := invitation == invitationAccepted
	inTx := enqueueVerification
	switch {
	case !invited && !open:
		if invitation != "" { // tells what is wrong with the link
			return webutil.NewError(fiber.StatusForbidden, invitation, "The invitation does not let this address register")
		}
		return errRegistrationClosed
	case !invited:
		request.InvitationToken = ""
		if err := mail.Require(ctx); err != nil {
			return err
		}
	case !open:
		inTx = requireJoined
	}

	existingUser, _ := queries.DB.GetUserByEmail(ctx, request.Email)
	if existingUser != nil {
		return errEmailTaken
	}

	hashedPassword, err := password.GeneratePassword(request.Password)
	if err != nil {
		logging.Log.Err(err).Msg("Failed to hash password")
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	user, err := queries.DB.CreateInvitedUser(ctx, request.Email, hashedPassword, request.FirstName, request.LastName, request.InvitationToken, inTx)
	if errors.Is(err, queries.ErrEmailTaken) { // by an archived user, or at this moment
		return errEmailTaken
	}
	if errors.Is(err, errInvitationGone) {
		return errInvitationGone
	}
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	logging.Log.Info().Str("user_id", user.ID).Msg("User registered successfully")

	message := "Registration successful. You can sign in now."
	if !user.EmailVerified {
		message = "Registration successful. Please check your email to verify your account."
		if invited {
			invitation = webutil.CodeInvitationInvalid // it was revoked or used after the check
		}
	}

	data := map[string]string{"user_id": user.ID}
	if invitation != "" {
		data["invitation"] = invitation
	}
	return webutil.Response(c, fiber.StatusOK, message, data)
}

// SignOut closes the session of the cookie. It needs no access token: that may have expired already.
func SignOut(c fiber.Ctx) error {
	if err := session.End(c); err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Logout Successfully", nil)
}

// RefreshToken renews the session of the cookie: a new access token in the answer, a new refresh
// token in the cookie.
func RefreshToken(c fiber.Ctx) error {
	access, err := session.Rotate(c)
	if err != nil {
		return err
	}
	return respondWithToken(c, "Token refreshed", access)
}
