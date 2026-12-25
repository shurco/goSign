package handlers

import (
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	goredis "github.com/redis/go-redis/v9"
	"github.com/skip2/go-qrcode"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/security/password"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// twoFactorSetupTTL is the time between the QR code and the first code of the app.
const twoFactorSetupTTL = 10 * time.Minute

// twoFactorSetupKey is the Redis key of a secret that no code has confirmed yet.
func twoFactorSetupKey(userID string) string {
	return "2fa_setup:" + userID
}

// Enable2FA creates a secret for the authenticated user. 2FA starts to work, and the sessions
// change, only when Verify2FA gets the first code.
func Enable2FA(c fiber.Ctx) error {
	request := &models.Enable2FA{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}

	user, err := queries.DB.GetUserByID(c.Context(), authz.From(c).UserID)
	if err != nil {
		return err
	}
	if !password.ComparePasswords(user.Password, request.Password) {
		return errInvalidPassword
	}
	// Else the password alone would replace the secret, and turning it off needs a code too.
	if user.OTPEnabled {
		return fiber.NewError(fiber.StatusBadRequest, "2FA is already enabled. Disable it first.")
	}

	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "goSign",
		AccountName: user.Email,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return err
	}
	qrImage, err := qrcode.Encode(key.URL(), qrcode.Medium, 256)
	if err != nil {
		return err
	}

	// The secret stays here, so that a client cannot turn on one of its own without the password.
	if err := redis.Conn.Set(twoFactorSetupKey(user.ID), key.Secret(), twoFactorSetupTTL); err != nil {
		return fmt.Errorf("failed to store the 2FA setup: %w", err)
	}

	logging.Log.Info().Str("user_id", user.ID).Msg("2FA setup initiated")

	return webutil.Response(c, fiber.StatusOK, "Scan the QR code with your authenticator app", &models.TwoFactorSetupResponse{
		Secret: key.Secret(),
		QRCode: "data:image/png;base64," + base64.StdEncoding.EncodeToString(qrImage),
	})
}

// Verify2FA turns 2FA on with the first code for the secret from Enable2FA. It ends all sessions
// of the user, which were opened without a code; the caller goes on with the returned token pair.
func Verify2FA(c fiber.Ctx) error {
	request := &models.Verify2FA{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}

	userID := authz.From(c).UserID
	setupKey := twoFactorSetupKey(userID)
	secret, err := redis.Conn.Get(setupKey).Result()
	if errors.Is(err, goredis.Nil) {
		return fiber.NewError(fiber.StatusBadRequest, "2FA setup not found or expired. Start it again.")
	}
	if err != nil {
		return fmt.Errorf("failed to read the 2FA setup: %w", err)
	}
	if !totp.Validate(request.Code, secret) {
		return errInvalid2FACode
	}

	sessionVersion, err := queries.DB.Enable2FA(c.Context(), userID, secret, middleware.SessionVersion(c))
	if err != nil {
		return changeFailed(err)
	}
	if _, err := redis.Conn.Delete(c.Context(), setupKey); err != nil {
		logging.Log.Err(err).Msg("Failed to delete the 2FA setup")
	}

	logging.Log.Info().Str("user_id", userID).Msg("2FA enabled successfully")

	return respondWithNewSession(c, "2FA enabled successfully", sessionVersion)
}

// Disable2FA disables 2FA for authenticated user. It ends all sessions of the user; the caller
// goes on with the returned token pair.
func Disable2FA(c fiber.Ctx) error {
	request := &models.Disable2FA{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}

	user, err := queries.DB.GetUserByID(c.Context(), authz.From(c).UserID)
	if err != nil {
		return err
	}
	if !password.ComparePasswords(user.Password, request.Password) {
		return errInvalidPassword
	}
	secret, err := queries.DB.GetOTPSecret(c.Context(), user.ID)
	if err != nil {
		return err
	}
	if !totp.Validate(request.Code, secret) {
		return errInvalid2FACode
	}

	sessionVersion, err := queries.DB.Disable2FA(c.Context(), user.ID, user.SessionVersion)
	if err != nil {
		return changeFailed(err)
	}

	logging.Log.Info().Str("user_id", user.ID).Msg("2FA disabled successfully")

	return respondWithNewSession(c, "2FA disabled successfully", sessionVersion)
}

// changeFailed tells a session that has ended meanwhile from other errors.
func changeFailed(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return middleware.ErrSessionEnded
	}
	return err
}

// respondWithNewSession answers with a token pair in the organization of the request.
func respondWithNewSession(c fiber.Ctx, message string, sessionVersion int) error {
	principal := authz.From(c)
	access, refresh, err := services.IssueAuthTokens(c.Context(), principal.UserID, principal.OrgID, sessionVersion)
	if err != nil {
		return err
	}
	return respondWithTokens(c, message, access, refresh)
}
