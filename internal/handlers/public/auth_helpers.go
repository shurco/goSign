package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// parseAndValidate parses request body and validates it
func parseAndValidate(c fiber.Ctx, v any) error {
	if err := c.Bind().JSON(v); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if err := webutil.ValidateStruct(v); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	return nil
}

// revokeRefreshToken makes the refresh token unusable. One that is expired or not ours is so already.
func revokeRefreshToken(raw string) {
	claims, err := middleware.ParseToken(raw, middleware.TokenRefresh)
	if err != nil {
		return
	}
	if _, err := redis.Conn.Delete(services.RefreshTokenKey(claims.ID)); err != nil {
		logging.Log.Err(err).Msg("Failed to delete refresh token")
	}
}

// respondWithTokens answers with a token pair.
func respondWithTokens(c fiber.Ctx, message, accessToken, refreshToken string) error {
	return webutil.Response(c, fiber.StatusOK, message, map[string]string{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
	})
}
