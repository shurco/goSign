package handlers

import (
	"github.com/gofiber/fiber/v3"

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

// respondWithTokens answers with a token pair.
func respondWithTokens(c fiber.Ctx, message, accessToken, refreshToken string) error {
	return webutil.Response(c, fiber.StatusOK, message, map[string]string{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
	})
}
