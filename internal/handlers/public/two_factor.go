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

// Enable2FA creates a secret for the authenticated user. 2FA starts to work, and the other sessions
// end, only when Verify2FA gets the first code.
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

// Verify2FA turns 2FA on with the first code for the secret from Enable2FA. It ends the other
// sessions of the user, which were opened without a code.
func Verify2FA(c fiber.Ctx) error {
	request := &models.Verify2FA{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}

	principal := authz.From(c)
	userID := principal.UserID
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

	if err := queries.DB.Enable2FA(c.Context(), userID, principal.SessionID, secret); err != nil {
		return changeFailed(err)
	}
	if _, err := redis.Conn.Delete(c.Context(), setupKey); err != nil {
		logging.Log.Err(err).Msg("Failed to delete the 2FA setup")
	}

	logging.Log.Info().Str("user_id", userID).Msg("2FA enabled successfully")

	return webutil.Response(c, fiber.StatusOK, "2FA enabled successfully", nil)
}

// Disable2FA disables 2FA for authenticated user. It ends the other sessions of the user.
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

	if err := queries.DB.Disable2FA(c.Context(), user.ID, authz.From(c).SessionID); err != nil {
		return changeFailed(err)
	}

	logging.Log.Info().Str("user_id", user.ID).Msg("2FA disabled successfully")

	return webutil.Response(c, fiber.StatusOK, "2FA disabled successfully", nil)
}

// changeFailed tells a session that has ended meanwhile from other errors.
func changeFailed(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return middleware.ErrSessionEnded
	}
	return err
}
