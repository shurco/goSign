package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	goredis "github.com/redis/go-redis/v9"

	"github.com/shurco/gosign/internal/handlers/requires"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/security/password"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// Errors that more than one handler answers with.
var (
	errEmailTaken          = webutil.NewError(fiber.StatusBadRequest, webutil.CodeEmailTaken, "User with this email already exists")
	errInvalidCredentials  = webutil.NewError(fiber.StatusBadRequest, webutil.CodeInvalidCredentials, "Invalid email or password")
	errInvalid2FACode      = webutil.NewError(fiber.StatusBadRequest, webutil.CodeInvalid2FACode, "Invalid 2FA code")
	errInvalidPassword     = webutil.NewError(fiber.StatusBadRequest, webutil.CodeCurrentPasswordInvalid, "Invalid password")
	errLinkInvalid         = webutil.NewError(fiber.StatusBadRequest, webutil.CodeTokenInvalid, "Invalid or expired token")
	errRefreshTokenRevoked = webutil.NewError(fiber.StatusUnauthorized, webutil.CodeTokenInvalid, "Refresh token not found or revoked")
)

// SignUp handles user registration
func SignUp(c fiber.Ctx) error {
	request := &models.SignUp{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}

	ctx := c.Context()

	// The first user is verified at once, so a new server needs no email settings.
	hasUsers, err := queries.DB.HasUsers(ctx)
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}
	invitation, err := checkInvitation(ctx, request.InvitationToken, request.Email)
	if err != nil {
		logging.Log.Err(err).Msg("Failed to check the invitation")
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}
	invited := invitation == invitationAccepted
	if !invited {
		request.InvitationToken = ""
	}
	if hasUsers && !invited {
		if err := requires.Email(ctx); err != nil {
			return err
		}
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

	user, err := queries.DB.CreateInvitedUser(ctx, request.Email, hashedPassword, request.FirstName, request.LastName, request.InvitationToken, enqueueVerification)
	if errors.Is(err, queries.ErrEmailTaken) { // by an archived user, or at this moment
		return errEmailTaken
	}
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	logging.Log.Info().Str("user_id", user.ID).Str("email", user.Email).Msg("User registered successfully")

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

// SignOut logs out user and invalidates refresh token
func SignOut(c fiber.Ctx) error {
	type SignOutRequest struct {
		RefreshToken string `json:"refresh_token"`
	}

	var req SignOutRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	services.RevokeRefreshToken(req.RefreshToken)
	return webutil.Response(c, fiber.StatusOK, "Logout Successfully", nil)
}

// RefreshToken refreshes access token using refresh token
func RefreshToken(c fiber.Ctx) error {
	type RefreshRequest struct {
		RefreshToken string `json:"refresh_token" validate:"required"`
	}

	var req RefreshRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	// Validate refresh token
	claims, err := middleware.ParseToken(req.RefreshToken, middleware.TokenRefresh)
	if err != nil {
		return webutil.NewError(fiber.StatusUnauthorized, webutil.CodeTokenInvalid, "Invalid refresh token")
	}

	// Check if token exists in Redis
	refreshKey := services.RefreshTokenKey(claims.ID)
	err = redis.Conn.Get(refreshKey).Err()
	if errors.Is(err, goredis.Nil) {
		return errRefreshTokenRevoked
	}
	if err != nil {
		// Not 401: the web app signs the user out on it, and the token may be good.
		logging.Log.Err(err).Msg("Failed to read the refresh token")
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	// The user stays in the organization of the token while they are a member of it.
	newAccessToken, newRefreshToken, err := services.IssueAuthTokens(c.Context(), claims.Subject, claims.OrgID, claims.SessionVersion)
	if errors.Is(err, middleware.ErrSessionEnded) {
		services.RevokeRefreshToken(req.RefreshToken)
		return errRefreshTokenRevoked
	}
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	// The old token goes last, so that a Redis error above does not sign the user out.
	// Of parallel requests with one token only the one that deletes it gets the new pair.
	deleted, err := redis.Conn.Delete(refreshKey)
	if err != nil {
		logging.Log.Err(err).Msg("Failed to delete the used refresh token")
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}
	if deleted == 0 {
		services.RevokeRefreshToken(newRefreshToken)
		return errRefreshTokenRevoked
	}

	return respondWithTokens(c, "Token refreshed", newAccessToken, newRefreshToken)
}
