package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/pkg/utils/webutil"
)

// respondWithTokens answers with a token pair.
func respondWithTokens(c fiber.Ctx, message, accessToken, refreshToken string) error {
	return webutil.Response(c, fiber.StatusOK, message, map[string]string{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
	})
}
