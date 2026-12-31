package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"

	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/security/password"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// comparePasswords is replaced by tests to see what SignIn compares.
var comparePasswords = password.ComparePasswords

// absentUserHash is checked when no account has the address, so that the answer takes
// as long as for a wrong password. It matches nobody; its cost must be password.DefaultCost.
const absentUserHash = "$2a$10$bBeKwxz2WM2I.WssUom5QO2BRoQdDZSiW2FKH5zGArTJPURBn45Ve"

// SignIn handles user login with optional 2FA
func SignIn(c fiber.Ctx) error {
	request := &models.SignIn{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}

	if err := takeAttempt(c, request.Email); err != nil {
		return err
	}
	err := signIn(c, request)
	if !errors.Is(err, errInvalidCredentials) && !errors.Is(err, errInvalid2FACode) {
		giveAttemptBack(c, request.Email)
	}
	return err
}

// signIn checks the password and the code.
func signIn(c fiber.Ctx, request *models.SignIn) error {
	ctx := c.Context()

	user, err := queries.DB.GetUserByEmail(ctx, request.Email) // nil if no account has the address
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	hash := absentUserHash
	if user != nil {
		hash = user.Password
	}

	// Verify password
	if !comparePasswords(hash, request.Password) || user == nil {
		return errInvalidCredentials
	}

	// Check if email is verified
	if !user.EmailVerified {
		// The password was right, so telling that the server cannot send reveals nothing.
		if err := mail.Require(ctx); err != nil {
			return err
		}
		message := "Please verify your email before logging in. We sent you a new link."
		var data any // {"sent": false} tells the client that no email is on its way
		if verificationsPerAddress.Count(ctx, middleware.EmailKey(user.Email)) > 0 {
			message = "Please verify your email before logging in. We have sent you several links already, use the newest one."
			data = map[string]any{"sent": false}
		} else if err := enqueueVerification(ctx, queries.DB.Pool, user); err != nil { // one email a minute at most
			logging.Log.Err(err).Str("user_id", user.ID).Msg("Failed to send verification email")
			message = "Please verify your email before logging in. The email could not be sent. Try again later."
			data = map[string]any{"sent": false}
		}
		return webutil.NewErrorData(fiber.StatusBadRequest, webutil.CodeEmailNotVerified, message, data)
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
	if err := queries.DB.UpdateLoginInfo(ctx, user.ID, user.SessionVersion, c.IP()); err != nil {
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

	failuresPerClient.Reset(c.Context(), clientKey(c, request.Email))
	return respondWithTokens(c, "Login Successfully", accessToken, refreshToken)
}
