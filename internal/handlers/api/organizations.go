package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// OrganizationHandler handles organization-related requests
type OrganizationHandler struct {
	organizationQueries *queries.OrganizationQueries
	userQueries         *queries.UserQueries
}

// NewOrganizationHandler creates a new organization handler
func NewOrganizationHandler(organizationQueries *queries.OrganizationQueries, userQueries *queries.UserQueries) *OrganizationHandler {
	return &OrganizationHandler{
		organizationQueries: organizationQueries,
		userQueries:         userQueries,
	}
}

// CreateOrganization creates a new organization
// @Summary Create organization
// @Description Create a new organization and make the current user its owner
// @Tags organizations
// @Accept json
// @Produce json
// @Param request body models.Organization true "Organization data"
// @Success 201 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company [post]
func (h *OrganizationHandler) CreateOrganization(c fiber.Ctx) error {
	// Parse request body
	var req models.Organization
	if err := c.Bind().JSON(&req); err != nil {
		log.Error().Err(err).Msg("Failed to parse organization request")
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	// Validate input
	if req.Name == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Organization name is required", nil)
	}

	if len(req.Name) > 100 {
		return webutil.Response(c, fiber.StatusBadRequest, "Organization name must be less than 100 characters", nil)
	}

	if len(req.Description) > 500 {
		return webutil.Response(c, fiber.StatusBadRequest, "Organization description must be less than 500 characters", nil)
	}

	// Create organization
	org := &models.Organization{
		ID:          uuid.New().String(),
		Name:        req.Name,
		Description: req.Description,
	}

	if err := h.organizationQueries.CreateOrganization(c.Context(), org, authz.From(c).UserID); err != nil {
		log.Error().Err(err).Msg("Failed to create organization")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create organization", nil)
	}

	return webutil.Response(c, fiber.StatusCreated, "Organization created successfully", map[string]any{
		"organization": org,
	})
}

// GetUserOrganizations returns organizations where the user is a member
// @Summary Get user organizations
// @Description Get all organizations where the current user is a member
// @Tags organizations
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company [get]
func (h *OrganizationHandler) GetUserOrganizations(c fiber.Ctx) error {
	// Get organizations
	organizations, err := h.organizationQueries.GetUserOrganizations(c.Context(), authz.From(c).UserID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get user organizations")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get organizations", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Organizations retrieved successfully", map[string]any{
		"organizations": organizations,
	})
}

// GetOrganization returns organization details
// @Summary Get organization
// @Description Get organization details by ID
// @Tags organizations
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id} [get]
func (h *OrganizationHandler) GetOrganization(c fiber.Ctx) error {
	orgID := authz.From(c).OrgID

	// Get organization
	org, err := h.organizationQueries.GetOrganization(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get organization")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get organization", nil)
	}

	if org == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Organization not found", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Organization retrieved successfully", map[string]any{
		"organization": org,
	})
}

// UpdateOrganization updates organization details
// @Summary Update organization
// @Description Update organization name and description
// @Tags organizations
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param request body map[string]string true "Update data"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id} [put]
func (h *OrganizationHandler) UpdateOrganization(c fiber.Ctx) error {
	orgID := authz.From(c).OrgID

	// Parse request body
	var req map[string]string
	if err := c.Bind().JSON(&req); err != nil {
		log.Error().Err(err).Msg("Failed to parse update request")
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	name, hasName := req["name"]
	description, hasDescription := req["description"]

	if !hasName && !hasDescription {
		return webutil.Response(c, fiber.StatusBadRequest, "At least one field must be provided", nil)
	}

	if hasName && (name == "" || len(name) > 100) {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid organization name", nil)
	}

	if hasDescription && len(description) > 500 {
		return webutil.Response(c, fiber.StatusBadRequest, "Organization description too long", nil)
	}

	// Update organization
	if err := h.organizationQueries.UpdateOrganization(c.Context(), orgID, name, description); err != nil {
		log.Error().Err(err).Msg("Failed to update organization")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to update organization", nil)
	}

	// Get updated organization to return
	updatedOrg, err := h.organizationQueries.GetOrganization(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get updated organization")
		// Still return success as update was successful
		return webutil.Response(c, fiber.StatusOK, "Organization updated successfully", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Organization updated successfully", map[string]any{
		"organization": updatedOrg,
	})
}

// DeleteOrganization deletes an organization (owner only)
// @Summary Delete organization
// @Description Delete organization (only owner can perform this action)
// @Tags organizations
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id} [delete]
func (h *OrganizationHandler) DeleteOrganization(c fiber.Ctx) error {
	orgID := authz.From(c).OrgID

	// Delete organization
	if err := h.organizationQueries.DeleteOrganization(c.Context(), orgID); err != nil {
		log.Error().Err(err).Msg("Failed to delete organization")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to delete organization", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Organization deleted successfully", nil)
}

// issueSwitchTokens exchanges the access token of the request for a new token pair.
func issueSwitchTokens(c fiber.Ctx, user *queries.UserRecord, orgID string) (access, refresh string, err error) {
	access, refresh, err = services.IssueAuthTokens(user, orgID, middleware.TokenIssuedAt(c))
	if errors.Is(err, services.ErrSessionEnded) {
		return "", "", fiber.NewError(fiber.StatusUnauthorized, "Unauthorized")
	}
	if err != nil {
		return "", "", fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return access, refresh, nil
}

// SwitchOrganization switches the current user's context to a different organization. Admin only.
// @Summary Switch organization context
// @Description Switch to a different organization and get new access tokens (administrators only)
// @Tags organizations
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id}/switch [post]
func (h *OrganizationHandler) SwitchOrganization(c fiber.Ctx) error {
	principal := authz.From(c)
	userRecord, err := h.userQueries.GetUserByID(c.Context(), principal.UserID)
	if err != nil || userRecord == nil {
		return webutil.Response(c, fiber.StatusUnauthorized, "User not found", nil)
	}

	// Get organization details
	org, err := h.organizationQueries.GetOrganization(c.Context(), principal.OrgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get organization")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get organization", nil)
	}

	if org == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Organization not found", nil)
	}

	accessToken, refreshToken, err := issueSwitchTokens(c, userRecord, principal.OrgID)
	if err != nil {
		return err
	}

	return webutil.Response(c, fiber.StatusOK, "Organization switched successfully", map[string]any{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"organization": map[string]any{
			"id":   org.ID,
			"name": org.Name,
		},
		"role": principal.Role,
	})
}

// ExitOrganization switches the current user's context to personal account (no organization). Admin only.
// @Summary Exit organization context
// @Description Switch to personal account and get new access tokens (administrators only)
// @Tags organizations
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/switch [post]
func (h *OrganizationHandler) ExitOrganization(c fiber.Ctx) error {
	userRecord, err := h.userQueries.GetUserByID(c.Context(), authz.From(c).UserID)
	if err != nil || userRecord == nil {
		return webutil.Response(c, fiber.StatusUnauthorized, "User not found", nil)
	}

	accessToken, refreshToken, err := issueSwitchTokens(c, userRecord, "")
	if err != nil {
		return err
	}

	return webutil.Response(c, fiber.StatusOK, "Exited organization successfully", map[string]any{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"organization":  nil,
	})
}

// RegisterRoutes registers all organization routes
func (h *OrganizationHandler) RegisterRoutes(router fiber.Router) {
	// Organization CRUD
	router.Post("", authz.Require(authz.ProfileManage), h.CreateOrganization)
	router.Get("", authz.Require(authz.ProfileManage), h.GetUserOrganizations)
	router.Get("/:organization_id", middleware.PathOrganization, authz.Require(authz.OrgRead), h.GetOrganization)
	router.Put("/:organization_id", middleware.PathOrganization, authz.Require(authz.OrgUpdate), h.UpdateOrganization)
	router.Delete("/:organization_id", middleware.PathOrganization, authz.Require(authz.OrgDelete), h.DeleteOrganization)

	// Organization switching
	router.Post("/switch", authz.Require(authz.ServerManage), h.ExitOrganization) // Must be before /:organization_id/switch
	router.Post("/:organization_id/switch", authz.Require(authz.ServerManage), middleware.PathOrganization, h.SwitchOrganization)
}
