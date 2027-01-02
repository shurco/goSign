package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// respondWithToken answers with the access token of a session. The refresh token is only in the
// cookie, where no script reads it.
func respondWithToken(c fiber.Ctx, message, accessToken string) error {
	return webutil.Response(c, fiber.StatusOK, message, map[string]string{
		"access_token": accessToken,
		"token_type":   "Bearer",
	})
}
