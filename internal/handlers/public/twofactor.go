package handlers

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	goredis "github.com/redis/go-redis/v9"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/internal/twofactor"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/security/password"
	"github.com/shurco/firmisto/pkg/storage/redis"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// twoFactorSetupTTL is the time between the QR code and the first code of the app.
const twoFactorSetupTTL = 10 * time.Minute

var (
	errTwoFactorOn  = fiber.NewError(fiber.StatusBadRequest, "2FA is already enabled. Disable it first.")
	errTwoFactorOff = fiber.NewError(fiber.StatusBadRequest, "2FA is not enabled")
	errNoSetup      = fiber.NewError(fiber.StatusBadRequest, "2FA setup not found or expired. Start it again.")
)

// twoFactorSetupKey is the Redis key of a secret that no code has confirmed yet.
func twoFactorSetupKey(userID string) string {
	return "2fa_setup:" + userID
}

// SetupTwoFactor makes a secret for the authenticated user and shows it once. 2FA starts to work
// when Enable2FA gets the first code of it.
func SetupTwoFactor(c fiber.Ctx) error {
	request := &models.SetupTwoFactor{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	// The confirmation is spent by Enable2FA, which asks for it again.
	user, _, err := provenUser(c, request.Password, request.Confirmation)
	if err != nil {
		return err
	}
	// Else the password alone would replace the secret, and turning it off needs a code too.
	if user.OTPEnabled {
		return errTwoFactorOn
	}

	secret, qr, err := twofactor.NewSecret(user.Email)
	if err != nil {
		return err
	}
	// The secret stays here, so that a client cannot turn on one of its own without the password.
	stored, err := secrets.Encrypt([]byte(secret))
	if err != nil {
		return err
	}
	if err := redis.Conn.Set(twoFactorSetupKey(user.ID), stored, twoFactorSetupTTL); err != nil {
		return fmt.Errorf("failed to store the 2FA setup: %w", err)
	}

	logging.Log.Info().Str("user_id", user.ID).Msg("2FA setup initiated")

	return webutil.Response(c, fiber.StatusOK, "Scan the QR code with your authenticator app", &models.TwoFactorSetupResponse{
		Secret: secret,
		QRCode: "data:image/png;base64," + base64.StdEncoding.EncodeToString(qr),
	})
}

// Enable2FA turns 2FA on with the first code for the secret from SetupTwoFactor and answers with the
// recovery codes. It ends the other sessions of the user, which were opened without a code.
func Enable2FA(c fiber.Ctx) error {
	request := &models.TwoFactorProof{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	user, spend, err := provenUser(c, request.Password, request.Confirmation)
	if err != nil {
		return err
	}
	if user.OTPEnabled {
		return errTwoFactorOn
	}

	ctx := c.Context()
	secret, err := pendingSecret(user.ID)
	if err != nil {
		return err
	}
	step, ok := twofactor.Step(secret, request.Code, time.Now())
	if !ok {
		return errInvalid2FACode
	}
	// Of two requests at once only one goes on, or the codes of one answer would not work.
	claimed, err := redis.Conn.Delete(ctx, twoFactorSetupKey(user.ID))
	if err != nil {
		return fmt.Errorf("failed to end the 2FA setup: %w", err)
	}
	if claimed == 0 {
		return errNoSetup
	}
	if err := spend(); err != nil {
		return err
	}

	codes := twofactor.NewRecoveryCodes()
	err = queries.DB.Enable2FA(ctx, user.ID, authz.From(c).SessionID, secret, step, codes, notice(ctx, user.ID, "two_factor_on"))
	if err != nil {
		return changeFailed(err)
	}

	logging.Log.Info().Str("user_id", user.ID).Msg("2FA enabled")

	return webutil.Response(c, fiber.StatusOK, "2FA enabled successfully", &models.RecoveryCodes{RecoveryCodes: codes})
}

// Disable2FA turns 2FA off for the authenticated user. It ends the other sessions of the user.
func Disable2FA(c fiber.Ctx) error {
	request := &models.TwoFactorProof{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	user, err := proveTwoFactor(c, request)
	if err != nil {
		return err
	}

	ctx := c.Context()
	if err := queries.DB.Disable2FA(ctx, user.ID, authz.From(c).SessionID, notice(ctx, user.ID, "two_factor_off")); err != nil {
		return changeFailed(err)
	}

	logging.Log.Info().Str("user_id", user.ID).Msg("2FA disabled")

	return webutil.Response(c, fiber.StatusOK, "2FA disabled successfully", nil)
}

// NewRecoveryCodes answers with another set of recovery codes; the ones before stop working.
func NewRecoveryCodes(c fiber.Ctx) error {
	request := &models.TwoFactorProof{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	user, err := proveTwoFactor(c, request)
	if err != nil {
		return err
	}

	codes := twofactor.NewRecoveryCodes()
	ctx := c.Context()
	err = queries.DB.ReplaceRecoveryCodes(ctx, user.ID, authz.From(c).SessionID, codes, notice(ctx, user.ID, "recovery_codes_replaced"))
	if err != nil {
		return changeFailed(err)
	}

	logging.Log.Info().Str("user_id", user.ID).Msg("New recovery codes")

	return webutil.Response(c, fiber.StatusOK, "New recovery codes", &models.RecoveryCodes{RecoveryCodes: codes})
}

// provenUser returns the user of the request if they prove who they are: with their password, or,
// for an account that has none, with a confirmation through the sign-in provider. spend uses the
// confirmation up, see oidcConfirmation.
func provenUser(c fiber.Ctx, given, confirmation string) (user *queries.UserRecord, spend func() error, err error) {
	user, err = queries.DB.GetUserByID(c.Context(), authz.From(c).UserID)
	if err != nil {
		return nil, nil, err
	}
	spend = func() error { return nil }
	switch {
	case user.Password != "":
		if !password.ComparePasswords(user.Password, given) {
			return nil, nil, errInvalidPassword
		}
	case confirmation != "":
		spend, err = oidcConfirmation(c.Context(), user, confirmation)
	default:
		err = webutil.NewError(fiber.StatusBadRequest, webutil.CodePasswordNotSet, "The account has no password yet. Set one with the link for a forgotten password")
	}
	return user, spend, err
}

// proveTwoFactor asks for both factors before a change of 2FA, and uses the code up.
func proveTwoFactor(c fiber.Ctx, request *models.TwoFactorProof) (*queries.UserRecord, error) {
	user, spend, err := provenUser(c, request.Password, request.Confirmation)
	if err != nil {
		return nil, err
	}
	if !user.OTPEnabled {
		return nil, errTwoFactorOff
	}
	if err := useCode(c.Context(), user.ID, request.Code); err != nil {
		return nil, err
	}
	return user, spend()
}

// useCode uses up a code of the app or a recovery code of the user; errInvalid2FACode if it is none
// that works. A recovery code sends an email.
func useCode(ctx context.Context, userID, code string) error {
	var ok bool
	if twofactor.IsAppCode(code) {
		secret, err := queries.DB.GetOTPSecret(ctx, userID)
		if err != nil {
			return err
		}
		step, fits := twofactor.Step(secret, code, time.Now())
		if fits {
			if ok, err = queries.DB.UseOTPStep(ctx, userID, step); err != nil {
				return err
			}
		}
	} else {
		var err error
		if ok, err = queries.DB.UseRecoveryCode(ctx, userID, code, notice(ctx, userID, "recovery_code_used")); err != nil {
			return err
		}
	}
	if !ok {
		return errInvalid2FACode
	}
	return nil
}

// pendingSecret returns the secret of SetupTwoFactor that waits for its first code.
func pendingSecret(userID string) (string, error) {
	stored, err := redis.Conn.Get(twoFactorSetupKey(userID)).Result()
	if errors.Is(err, goredis.Nil) {
		return "", errNoSetup
	}
	if err != nil {
		return "", fmt.Errorf("failed to read the 2FA setup: %w", err)
	}
	secret, err := secrets.Decrypt(stored)
	if err != nil {
		return "", fmt.Errorf("failed to read the 2FA setup: %w", err)
	}
	return string(secret), nil
}

// notice puts the email about a change of 2FA into the queue with the change.
func notice(ctx context.Context, userID, template string) func(queries.Querier) error {
	return func(tx queries.Querier) error {
		return jobs.Enqueue(ctx, tx, jobs.KindSecurityNotice, jobs.SecurityNotice{UserID: userID, Template: template}, time.Time{})
	}
}

// changeFailed tells a session that has ended meanwhile from other errors.
func changeFailed(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return middleware.ErrSessionEnded
	}
	return err
}
