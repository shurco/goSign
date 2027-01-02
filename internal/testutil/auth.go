package testutil

import (
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/models"
)

// FixtureUser describes an authenticated fixture principal.
type FixtureUser struct {
	ID             string
	OrganizationID string // the personal organization
	Email          string
	Name           string
	Role           models.UserRole
}

var (
	AdminUser = FixtureUser{
		ID:             "ebf1ee29-ef5a-4aa9-8e7a-121fbcfc90bc",
		OrganizationID: "19ecfd4a-caf1-4ac9-91d7-21973fc9de31",
		Email:          "admin@firmisto.local",
		Name:           "Admin User",
		Role:           models.UserRoleAdmin,
	}
	User1 = FixtureUser{
		ID:             "ef3a3b04-4d81-40a7-a387-cc572f68e23d",
		OrganizationID: "375507c0-2d39-4d80-915a-6e89522915a7",
		Email:          "user1@firmisto.local",
		Name:           "User One",
		Role:           models.UserRoleUser,
	}
	User2 = FixtureUser{
		ID:             "b57349ba-8ce0-4606-a87b-c20a2848a0b2",
		OrganizationID: "c53aed39-0f8e-4926-843e-84db4a48de5c",
		Email:          "user2@firmisto.local",
		Name:           "User Two",
		Role:           models.UserRoleUser,
	}
)

// AuthMiddleware makes the user the principal of a handler test, as the owner of the organization.
func AuthMiddleware(user FixtureUser) fiber.Handler {
	return func(c fiber.Ctx) error {
		authz.Set(c, authz.Principal{
			UserID:      user.ID,
			OrgID:       user.OrganizationID,
			Role:        authz.RoleOwner,
			ServerAdmin: user.Role == models.UserRoleAdmin,
			Kind:        authz.KindUser,
		})
		return c.Next()
	}
}
