package handlers

import (
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	goredis "github.com/redis/go-redis/v9"
	"github.com/skip2/go-qrcode"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/security/password"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils/webutil"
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
	if hasUsers && !authMailer.Ready() {
		return webutil.Response(c, fiber.StatusServiceUnavailable, msgEmailNotConfigured, nil)
	}

	existingUser, _ := queries.DB.GetUserByEmail(ctx, request.Email)
	if existingUser != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "User with this email already exists", nil)
	}

	hashedPassword, err := password.GeneratePassword(request.Password)
	if err != nil {
		logging.Log.Err(err).Msg("Failed to hash password")
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	user, err := queries.DB.CreateUser(ctx, request.Email, hashedPassword, request.FirstName, request.LastName)
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	logging.Log.Info().Str("user_id", user.ID).Str("email", user.Email).Msg("User registered successfully")

	message := "Registration successful. You can sign in now."
	if !user.EmailVerified {
		message = "Registration successful. Please check your email to verify your account."
		if err := sendVerification(ctx, user); err != nil {
			logging.Log.Err(err).Str("user_id", user.ID).Msg("Failed to send verification email")
			message = "Account created, but the email could not be sent. Sign in to get a new link."
		}
	}

	return webutil.Response(c, fiber.StatusOK, message, map[string]string{
		"user_id": user.ID,
	})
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
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid or expired token", nil)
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
	startedAt := time.Now()

	user, err := queries.DB.GetUserByEmail(ctx, request.Email)
	hash := absentUserHash
	if err == nil {
		hash = user.Password
	}

	// Verify password
	if !comparePasswords(hash, request.Password) || err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid email or password", nil)
	}

	// Check if email is verified
	if !user.EmailVerified {
		message := "Please verify your email before logging in. We sent you a new link."
		if err := resendVerification(ctx, user); err != nil {
			logging.Log.Err(err).Str("user_id", user.ID).Msg("Failed to send verification email")
			message = "Please verify your email before logging in. The email could not be sent. Try again later."
		}
		return webutil.Response(c, fiber.StatusBadRequest, message, nil)
	}

	// Check 2FA if enabled
	if user.OTPEnabled {
		if request.Code == "" {
			return webutil.Response(c, fiber.StatusOK, "2FA code required", map[string]any{
				"requires_2fa": true,
			})
		}

		// Validate TOTP code
		valid := totp.Validate(request.Code, user.OTPSecret)
		if !valid {
			return webutil.Response(c, fiber.StatusBadRequest, "Invalid 2FA code", nil)
		}
	}

	// Update login info
	if err := queries.DB.UpdateLoginInfo(ctx, user.ID, c.IP()); err != nil {
		logging.Log.Err(err).Msg("Failed to update login info")
	}

	// Create tokens
	accessToken, refreshToken, err := services.IssueAuthTokens(user, "", startedAt)
	if errors.Is(err, services.ErrSessionEnded) {
		// The password was reset after it had been read above.
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid email or password", nil)
	}
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Login Successfully", map[string]string{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
	})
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

	invalidateRefreshToken(req.RefreshToken)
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
	userID, issuedAt, err := middleware.ValidateRefreshToken(req.RefreshToken)
	if err != nil {
		return webutil.Response(c, fiber.StatusUnauthorized, "Invalid refresh token", nil)
	}

	// Check if token exists in Redis
	refreshKey := fmt.Sprintf("refresh_token:%s", req.RefreshToken)
	storedUserID, err := redis.Conn.Get(refreshKey).Result()
	if err != nil && !errors.Is(err, goredis.Nil) {
		// Not 401: the web app signs the user out on it, and the token may be good.
		logging.Log.Err(err).Msg("Failed to read the refresh token")
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}
	if err != nil || storedUserID != userID {
		return webutil.Response(c, fiber.StatusUnauthorized, "Refresh token not found or revoked", nil)
	}

	ctx := c.Context()

	user, err := queries.DB.GetUserByID(ctx, userID)
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	newAccessToken, newRefreshToken, err := services.IssueAuthTokens(user, "", issuedAt)
	if errors.Is(err, services.ErrSessionEnded) {
		invalidateRefreshToken(req.RefreshToken)
		return webutil.Response(c, fiber.StatusUnauthorized, "Refresh token not found or revoked", nil)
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
		invalidateRefreshToken(newRefreshToken)
		return webutil.Response(c, fiber.StatusUnauthorized, "Refresh token not found or revoked", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Token refreshed", map[string]string{
		"access_token":  newAccessToken,
		"refresh_token": newRefreshToken,
		"token_type":    "Bearer",
	})
}

// ForgotPassword handles password reset request
func ForgotPassword(c fiber.Ctx) error {
	request := &models.ForgotPassword{}
	if err := parseAndValidate(c, request); err != nil {
		return err
	}

	if !authMailer.Ready() {
		return webutil.Response(c, fiber.StatusServiceUnavailable, msgEmailNotConfigured, nil)
	}

	// In the background, so that the response time does not reveal if the user exists.
	go sendPasswordReset(request.Email)

	return webutil.Response(c, fiber.StatusOK, "If the email exists, a password reset link has been sent", nil)
}

// ResetPassword handles password reset confirmation
func ResetPassword(c fiber.Ctx) error {
	request := &models.ResetPassword{}
	if err := parseAndValidate(c, request); err != nil {
		return err
	}

	ctx := c.Context()

	userID, err := queries.DB.ValidatePasswordResetToken(ctx, request.Token)
	if err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid or expired token", nil)
	}

	hashedPassword, err := password.GeneratePassword(request.NewPassword)
	if err != nil {
		logging.Log.Err(err).Msg("Failed to hash password")
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	if err := queries.DB.UpdatePassword(ctx, userID, hashedPassword); err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	// After the password change, so that the old password cannot open a session past the cutoff.
	// Before the token is marked as used, so that the same link works again if this fails.
	if err := services.EndUserSessions(userID); err != nil {
		logging.Log.Err(err).Str("user_id", userID).Msg("Failed to end the sessions after a password reset")
		return webutil.Response(c, fiber.StatusInternalServerError, "The password was changed, but the old sessions are still active. Please try again.", nil)
	}

	// The other links in the mailbox must not change the new password.
	if err := queries.DB.MarkUserPasswordResetTokensAsUsed(ctx, userID); err != nil {
		logging.Log.Err(err).Msg("Failed to mark tokens as used")
	}

	logging.Log.Info().Str("user_id", userID).Msg("Password reset successfully")

	return webutil.Response(c, fiber.StatusOK, "Password reset successfully", nil)
}

// Enable2FA enables 2FA for authenticated user
func Enable2FA(c fiber.Ctx) error {
	request := &models.Enable2FA{}
	if err := parseAndValidate(c, request); err != nil {
		return err
	}

	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return webutil.Response(c, fiber.StatusUnauthorized, "Unauthorized", nil)
	}

	ctx := c.Context()

	user, err := queries.DB.GetUserByID(ctx, userID)
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	if !password.ComparePasswords(user.Password, request.Password) {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid password", nil)
	}

	// Generate TOTP secret
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "goSign",
		AccountName: user.Email,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	// Generate QR code
	qrImage, err := qrcode.Encode(key.URL(), qrcode.Medium, 256)
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	qrBase64 := base64.StdEncoding.EncodeToString(qrImage)

	logging.Log.Info().Str("user_id", userID).Msg("2FA setup initiated")

	return webutil.Response(c, fiber.StatusOK, "Scan the QR code with your authenticator app", &models.TwoFactorSetupResponse{
		Secret: key.Secret(),
		QRCode: fmt.Sprintf("data:image/png;base64,%s", qrBase64),
	})
}

// Verify2FA verifies and activates 2FA
func Verify2FA(c fiber.Ctx) error {
	var request struct {
		Code   string `json:"code" validate:"required"`
		Secret string `json:"secret" validate:"required"`
	}
	if err := parseAndValidate(c, &request); err != nil {
		return err
	}

	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return webutil.Response(c, fiber.StatusUnauthorized, "Unauthorized", nil)
	}

	ctx := c.Context()

	valid := totp.Validate(request.Code, request.Secret)
	if !valid {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid 2FA code", nil)
	}

	if err := queries.DB.Enable2FA(ctx, userID, request.Secret); err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	logging.Log.Info().Str("user_id", userID).Msg("2FA enabled successfully")

	return webutil.Response(c, fiber.StatusOK, "2FA enabled successfully", nil)
}

// Disable2FA disables 2FA for authenticated user
func Disable2FA(c fiber.Ctx) error {
	request := &models.Disable2FA{}
	if err := parseAndValidate(c, request); err != nil {
		return err
	}

	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return webutil.Response(c, fiber.StatusUnauthorized, "Unauthorized", nil)
	}

	ctx := c.Context()

	user, err := queries.DB.GetUserByID(ctx, userID)
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	if !password.ComparePasswords(user.Password, request.Password) {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid password", nil)
	}

	// Verify 2FA code
	valid := totp.Validate(request.Code, user.OTPSecret)
	if !valid {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid 2FA code", nil)
	}

	// Disable 2FA
	if err := queries.DB.Disable2FA(ctx, userID); err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	logging.Log.Info().Str("user_id", userID).Msg("2FA disabled successfully")

	return webutil.Response(c, fiber.StatusOK, "2FA disabled successfully", nil)
}
