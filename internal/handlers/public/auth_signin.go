package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/oidc"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/session"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/security/password"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// comparePasswords is replaced by tests to see what SignIn compares.
var comparePasswords = password.ComparePasswords

// absentUserHash is checked when no account has the address, so that the answer takes
// as long as for a wrong password. It matches nobody; its cost must be password.DefaultCost.
const absentUserHash = "$2a$10$bBeKwxz2WM2I.WssUom5QO2BRoQdDZSiW2FKH5zGArTJPURBn45Ve"

// SignIn checks the password. It opens the session, or, with 2FA on, answers with a challenge for
// TwoFactorChallenge.
func SignIn(c fiber.Ctx) error {
	request := &models.SignIn{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}

	if err := takeAttempt(c, request.Email); err != nil {
		return err
	}
	err := signIn(c, request)
	if !errors.Is(err, errInvalidCredentials) {
		giveAttemptBack(c, request.Email)
	}
	return err
}

// signIn checks the password.
func signIn(c fiber.Ctx, request *models.SignIn) error {
	ctx := c.Context()

	user, err := queries.DB.GetUserByEmail(ctx, request.Email) // nil if no account has the address
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	// An account without a password, made by sign-in with another service, must not answer faster.
	hash := absentUserHash
	if user != nil && user.Password != "" {
		hash = user.Password
	}

	// Verify password. Without one of its own no account signs in, whatever the comparison says: the
	// hash above is in the source code.
	if !comparePasswords(hash, request.Password) || user == nil || user.Password == "" {
		return errInvalidCredentials
	}

	// With sign-in by password turned off, only the administrator of the server has one that works.
	// The answer is the one to a wrong password.
	settings, err := oidc.Load(ctx)
	if err != nil {
		return err
	}
	if !settings.PasswordAllowed(user.Role == int(models.UserRoleAdmin)) {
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

	if user.OTPEnabled {
		return respondWithChallenge(c, user, session.Password)
	}

	return openSession(c, user, session.Password)
}

// respondWithChallenge asks for the code of 2FA before there is a session.
func respondWithChallenge(c fiber.Ctx, user *queries.UserRecord, method session.Method) error {
	challenge, err := startChallenge(user, method)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "2FA code required", map[string]any{
		"two_factor": true,
		"challenge":  challenge,
	})
}

// openSession signs in whoever has proved who they are with the password or through the provider,
// and with the code if 2FA is on. user is the row as it was at that proof.
func openSession(c fiber.Ctx, user *queries.UserRecord, method session.Method) error {
	access, err := session.Create(c, user, method)
	if errors.Is(err, middleware.ErrSessionEnded) {
		// The password or 2FA was changed after it had been read.
		if method == session.OIDC {
			return errSignInExpired
		}
		return errInvalidCredentials
	}
	if err != nil {
		logging.Log.Err(err).Send()
		return webutil.Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
	}

	failuresPerClient.Reset(c.Context(), clientKey(c, user.Email))
	return respondWithToken(c, "Login Successfully", access)
}
