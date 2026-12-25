package handlers

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"
	goredis "github.com/redis/go-redis/v9"

	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/mail"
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
	errEmailNotConfigured  = webutil.NewError(fiber.StatusServiceUnavailable, webutil.CodeEmailNotConfigured, msgEmailNotConfigured)
	errInvalidCredentials  = webutil.NewError(fiber.StatusBadRequest, webutil.CodeInvalidCredentials, "Invalid email or password")
	errInvalid2FACode      = webutil.NewError(fiber.StatusBadRequest, webutil.CodeInvalid2FACode, "Invalid 2FA code")
	errInvalidPassword     = webutil.NewError(fiber.StatusBadRequest, webutil.CodeCurrentPasswordInvalid, "Invalid password")
	errLinkInvalid         = webutil.NewError(fiber.StatusBadRequest, webutil.CodeTokenInvalid, "Invalid or expired token")
	errRefreshTokenRevoked = webutil.NewError(fiber.StatusUnauthorized, webutil.CodeTokenInvalid, "Refresh token not found or revoked")
)

// SignUp handles user registration
func SignUp(c fiber.Ctx) error {
	request := &models.SignUp{}
	if err := parseAndValidate(c, request); err != nil {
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
	if hasUsers && !invited && !mail.Ready(ctx) {
		return errEmailNotConfigured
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

// VerifyEmail handles email verification
func VerifyEmail(c fiber.Ctx) error {
	token := c.Query("token")
	if token == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Token is required", nil)
	}

	ctx := c.Context()

	userID, err := queries.DB.ValidateEmailVerificationToken(ctx, token)
	if err != nil {
		return errLinkInvalid
	}

	// Mark email as verified
	if err := queries.DB.MarkEmailAsVerified(ctx, userID); err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	// Mark token as used
	if err := queries.DB.MarkEmailVerificationTokenAsUsed(ctx, token); err != nil {
		logging.Log.Err(err).Msg("Failed to mark token as used")
	}

	logging.Log.Info().Str("user_id", userID).Msg("Email verified successfully")

	return webutil.Response(c, fiber.StatusOK, "Email verified successfully", nil)
}

// comparePasswords is replaced by tests to see what SignIn compares.
var comparePasswords = password.ComparePasswords

// absentUserHash is checked when no account has the address, so that the answer takes
// as long as for a wrong password. It matches nobody; its cost must be password.DefaultCost.
const absentUserHash = "$2a$10$bBeKwxz2WM2I.WssUom5QO2BRoQdDZSiW2FKH5zGArTJPURBn45Ve"

// SignIn handles user login with optional 2FA
func SignIn(c fiber.Ctx) error {
	request := &models.SignIn{}
	if err := parseAndValidate(c, request); err != nil {
		return err
	}

	ctx := c.Context()

	user, err := queries.DB.GetUserByEmail(ctx, request.Email)
	hash := absentUserHash
	if err == nil {
		hash = user.Password
	}

	// Verify password
	if !comparePasswords(hash, request.Password) || err != nil {
		return errInvalidCredentials
	}

	// Check if email is verified
	if !user.EmailVerified {
		message := "Please verify your email before logging in. We sent you a new link."
		if err := resendVerification(ctx, user); err != nil {
			logging.Log.Err(err).Str("user_id", user.ID).Msg("Failed to send verification email")
			message = "Please verify your email before logging in. The email could not be sent. Try again later."
		}
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodeEmailNotVerified, message)
	}

	// Check 2FA if enabled
	if user.OTPEnabled {
		if request.Code == "" {
			return webutil.Response(c, fiber.StatusOK, "2FA code required", map[string]any{
				"requires_2fa": true,
			})
		}

		// Validate TOTP code
		secret, err := queries.DB.GetOTPSecret(ctx, user.ID)
		if err != nil {
			return err
		}
		if !totp.Validate(request.Code, secret) {
			return errInvalid2FACode
		}
	}

	// Update login info
	if err := queries.DB.UpdateLoginInfo(ctx, user.ID, c.IP()); err != nil {
		logging.Log.Err(err).Msg("Failed to update login info")
	}

	// Create tokens
	accessToken, refreshToken, err := services.IssueAuthTokens(ctx, user.ID, "", user.SessionVersion)
	if errors.Is(err, middleware.ErrSessionEnded) {
		// The password was changed after it had been read above.
		return errInvalidCredentials
	}
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	return respondWithTokens(c, "Login Successfully", accessToken, refreshToken)
}

// SignOut logs out user and invalidates refresh token
func SignOut(c fiber.Ctx) error {
	type SignOutRequest struct {
		RefreshToken string `json:"refresh_token"`
	}

	var req SignOutRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, err.Error(), nil)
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
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, err.Error(), nil)
	}

	if req.RefreshToken == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "refresh_token is required", nil)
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

// ForgotPassword handles password reset request
func ForgotPassword(c fiber.Ctx) error {
	request := &models.ForgotPassword{}
	if err := parseAndValidate(c, request); err != nil {
		return err
	}
	ctx := c.Context()

	if !mail.Ready(ctx) {
		return errEmailNotConfigured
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
	if err := parseAndValidate(c, request); err != nil {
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

	return webutil.Response(c, fiber.StatusOK, "Password reset successfully", nil)
}
