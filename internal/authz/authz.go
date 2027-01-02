// Package authz knows who sends a request and what they may do.
package authz

import (
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/models"
)

// Kind tells a person from an API key.
type Kind string

const (
	KindUser   Kind = "user"
	KindAPIKey Kind = "api_key"
)

// Role is the role of a user in an organization.
type Role = models.OrganizationRole

const (
	RoleOwner  = models.OrganizationRoleOwner
	RoleAdmin  = models.OrganizationRoleAdmin
	RoleMember = models.OrganizationRoleMember
	RoleViewer = models.OrganizationRoleViewer
)

// Principal is who sends the request and the organization they work in.
type Principal struct {
	UserID      string // empty for an API key
	OrgID       string
	Role        Role // in the organization, or the one given to an API key
	ServerAdmin bool
	Kind        Kind
	KeyID       string // of an API key, empty for a person
	SessionID   string // of a person, empty for an API key
}

type principalKey struct{}

// Set stores the principal of the request.
func Set(c fiber.Ctx, p Principal) {
	c.Locals(principalKey{}, p)
}

// From returns the principal of the request; the zero value, which may do nothing, if there is none.
func From(c fiber.Ctx) Principal {
	return fiber.Locals[Principal](c, principalKey{})
}

// Require lets the request through only if its principal may do the action.
func Require(action Action) fiber.Handler {
	return func(c fiber.Ctx) error {
		p := From(c)
		if p.Kind == "" {
			return fiber.ErrUnauthorized
		}
		if !p.Can(action) {
			return fiber.NewError(fiber.StatusForbidden, "Insufficient permissions")
		}
		return c.Next()
	}
}
