package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
)

// RequireServerAdmin lets only server administrators through. The role is read
// from the database on every request, so a demotion applies at once. API key
// requests carry an account ID as user ID and are therefore rejected.
func RequireServerAdmin(uq *queries.UserQueries) fiber.Handler {
	return func(c fiber.Ctx) error {
		userID, err := GetUserID(c)
		if err != nil {
			return err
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
