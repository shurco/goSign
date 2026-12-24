package api

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/queries"
)

// GetUserID extracts user ID from request context
func GetUserID(c fiber.Ctx) (string, error) {
	userID := c.Locals("user_id")
	if userID == nil {
		return "", fiber.NewError(fiber.StatusUnauthorized, "User not authenticated")
	}

	userIDStr, ok := userID.(string)
	if !ok {
		return "", fiber.NewError(fiber.StatusInternalServerError, "Invalid user context")
	}

	return userIDStr, nil
}

// GetOrganizationID extracts organization ID from request context
func GetOrganizationID(c fiber.Ctx) (string, error) {
	orgID := c.Locals("organization_id")
	if orgID == nil {
		return "", nil // Organization ID is optional
	}

	orgIDStr, ok := orgID.(string)
	if !ok {
		return "", fiber.NewError(fiber.StatusInternalServerError, "Invalid organization context")
	}

	return orgIDStr, nil
}

// GetAccountID extracts account ID from request context. An account is the organization
// that the user opens after signing in, or the one of the API key.
func GetAccountID(c fiber.Ctx) (string, error) {
	// Try to get from context first
	accountID := c.Locals("account_id")
	if accountID != nil {
		accountIDStr, ok := accountID.(string)
		if ok && accountIDStr != "" {
			return accountIDStr, nil
		}
	}

	return "", fiber.NewError(fiber.StatusUnauthorized, "Account not found in context")
}

// ResolveAccountID extracts user_id from context and finds the organization the user
// opens after signing in.
func ResolveAccountID(c fiber.Ctx, uq *queries.UserQueries) (string, error) {
	if uq == nil {
		return "", fiber.NewError(fiber.StatusInternalServerError, "User queries not initialized")
	}
	userID, err := GetUserID(c)
	if err != nil {
		return "", err
	}
	accountID, err := uq.GetUserHomeOrganizationID(c.Context(), userID)
	if err != nil {
		return "", fiber.NewError(fiber.StatusInternalServerError, "Failed to resolve account")
	}
	if strings.TrimSpace(accountID) == "" {
		return "", fiber.NewError(fiber.StatusUnauthorized, "Account not found")
	}
	return accountID, nil
}

// GetOrganizationIDFromLocals extracts organization ID from fiber.Ctx locals.
// Returns empty string if not set. This is the canonical way to get org context.
func GetOrganizationIDFromLocals(c fiber.Ctx) string {
	if orgID := c.Locals("organization_id"); orgID != nil {
		if s, ok := orgID.(string); ok {
			return s
		}
	}
	return ""
}

// activeOrganizationID returns the organization the request works in: the one the user has
// switched to, else the account.
func activeOrganizationID(c fiber.Ctx) (string, error) {
	if orgID := GetOrganizationIDFromLocals(c); orgID != "" {
		return orgID, nil
	}
	return GetAccountID(c)
}
