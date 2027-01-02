package handlers

import (
	"context"
	"crypto/hmac"
	"encoding/hex"
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/security/password"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var (
	errSetupRequired      = webutil.NewError(fiber.StatusForbidden, webutil.CodeSetupRequired, "The server has no users yet. Open the setup link from its log")
	errRegistrationClosed = webutil.NewError(fiber.StatusForbidden, webutil.CodeRegistrationClosed, "Registration is closed. Ask for an invitation")
)

// SetupToken is the token of the setup link. It comes from the key of the server and from the database,
// so every replica and every start give the same one, nothing new is stored, and a token from the log of
// another database is worth nothing. It stops working with the first user.
func SetupToken(ctx context.Context) (string, error) {
	mark, err := queries.DB.DatabaseMark(ctx)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(secrets.MAC("setup link", mark)), nil
}

// Setup creates the administrator of a server that has no users, for who has the token from its log:
// otherwise whoever finds a new server first would own it. A wrong token and a server with users get
// the same answer.
func Setup(c fiber.Ctx) error {
	request := &models.Setup{}
	if err := webutil.BindJSON(c, request); err != nil {
		return err
	}
	if err := webutil.CheckNewPassword(request.Password); err != nil {
		return err
	}
	token, err := SetupToken(c.Context())
	if err != nil {
		return err
	}
	if !hmac.Equal([]byte(request.Token), []byte(token)) {
		return errLinkInvalid
	}

	hashedPassword, err := password.GeneratePassword(request.Password)
	if err != nil {
		return err
	}
	user, err := queries.DB.CreateFirstAdmin(c.Context(), request.Email, hashedPassword, request.FirstName, request.LastName)
	if errors.Is(err, queries.ErrHasUsers) {
		return errLinkInvalid
	}
	if err != nil {
		return err
	}

	logging.Log.Info().Str("user_id", user.ID).Msg("The administrator of the server is created")
	return webutil.Response(c, fiber.StatusOK, "Registration successful. You can sign in now.", map[string]string{"user_id": user.ID})
}
