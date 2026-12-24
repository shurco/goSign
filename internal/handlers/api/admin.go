package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
)

// RequireServerAdmin lets only server administrators through. The role is read
// from the database on every request, so a demotion applies at once. API key
// requests are rejected: a key belongs to an account, not to a user.
func RequireServerAdmin(uq *queries.UserQueries) fiber.Handler {
	return func(c fiber.Ctx) error {
		userID, err := GetUserID(c)
		if err != nil {
			return err
		}
		if auth := middleware.GetAuthContext(c); auth != nil && auth.Type == middleware.AuthTypeAPIKey {
			return fiber.NewError(fiber.StatusForbidden, "Administrator access required")
		}
		user, err := uq.GetUserByID(c.Context(), userID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err != nil || models.UserRole(user.Role) != models.UserRoleAdmin {
			return fiber.NewError(fiber.StatusForbidden, "Administrator access required")
		}
		return c.Next()
	}
}
