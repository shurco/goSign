package api

import (
	"errors"
	"strings"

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

var errPersonalOrganization = webutil.NewError(fiber.StatusConflict, webutil.CodePersonalOrganization, "This is not possible with a personal organization")

// trimSpace removes the spaces around an optional text of a request.
func trimSpace(text *string) {
	if text != nil {
		*text = strings.TrimSpace(*text)
	}
}

// CreateOrganization creates a new organization
// @Summary Create organization
// @Description Create a new organization and make the current user its owner. The user stays in the current organization
// @Tags organizations
// @Accept json
// @Produce json
// @Param request body models.CreateOrganization true "Organization data"
// @Success 201 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/organizations [post]
func (h *OrganizationHandler) CreateOrganization(c fiber.Ctx) error {
	var req models.CreateOrganization
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	trimSpace(&req.Name)
	if err := webutil.ValidateStruct(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	org := &models.Organization{ID: uuid.NewString(), Name: req.Name, Description: req.Description}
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
// @Description Get all organizations where the current user is a member, with the role of the user
// @Tags organizations
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/organizations [get]
func (h *OrganizationHandler) GetUserOrganizations(c fiber.Ctx) error {
	principal := authz.From(c)
	organizations, err := h.organizationQueries.GetUserOrganizations(c.Context(), principal.OrgID, principal.UserID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get user organizations")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get organizations", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Organizations retrieved successfully", map[string]any{
		"organizations": organizations,
	})
}

// currentOrganization answers 404 unless the organization in the path is the one of the
// request: the rights that are checked after it are only for that one.
func currentOrganization(c fiber.Ctx) error {
	orgID, err := webutil.UUIDParam(c, "organization_id")
	if err != nil {
		return err
	}
	if orgID != authz.From(c).OrgID {
		return fiber.ErrNotFound
	}
	return c.Next()
}

// GetOrganization returns the current organization
// @Summary Get organization
// @Description Get the organization of the token. Any other id answers 404
// @Tags organizations
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/organizations/{organization_id} [get]
func (h *OrganizationHandler) GetOrganization(c fiber.Ctx) error {
	org, err := h.organizationQueries.GetOrganization(c.Context(), authz.From(c).OrgID)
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

// UpdateOrganization updates the current organization
// @Summary Update organization
// @Description Update the name, description and language of the organization of the token. A missing field stays as it is
// @Tags organizations
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param request body models.UpdateOrganization true "Update data"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/organizations/{organization_id} [put]
func (h *OrganizationHandler) UpdateOrganization(c fiber.Ctx) error {
	var req models.UpdateOrganization
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	if req == (models.UpdateOrganization{}) {
		return fiber.NewError(fiber.StatusBadRequest, "At least one field must be provided")
	}
	trimSpace(req.Name)
	if err := webutil.ValidateStruct(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	org, err := h.organizationQueries.UpdateOrganization(c.Context(), authz.From(c).OrgID, req)
	if err != nil {
		return queryFailure(c, err, "Organization not found", "Failed to update organization")
	}

	return webutil.Response(c, fiber.StatusOK, "Organization updated successfully", map[string]any{
		"organization": org,
	})
}

// DeleteOrganization archives the current organization (owner only)
// @Summary Delete organization
// @Description Close the organization of the token for its members and API keys. The documents stay for the signers. A personal organization answers 409 personal_organization
// @Tags organizations
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/organizations/{organization_id} [delete]
func (h *OrganizationHandler) DeleteOrganization(c fiber.Ctx) error {
	principal := authz.From(c)
	err := h.organizationQueries.ArchiveOrganization(c.Context(), principal.OrgID)
	if errors.Is(err, queries.ErrPersonalOrganization) {
		return errPersonalOrganization
	}
	if err != nil {
		return queryFailure(c, err, "Organization not found", "Failed to delete organization")
	}

	log.Info().Str("organization_id", principal.OrgID).Str("user_id", principal.UserID).Msg("Organization archived")

	return webutil.Response(c, fiber.StatusOK, "Organization deleted successfully", nil)
}

type switchRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// usedRefreshToken reads the refresh token that openOrganization revokes from the body, which may be empty.
func usedRefreshToken(c fiber.Ctx) (string, error) {
	var req switchRequest
	if len(c.Body()) == 0 {
		return "", nil
	}
	if err := c.Bind().JSON(&req); err != nil {
		return "", fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	return req.RefreshToken, nil
}

// openOrganization returns the data of an answer: a token pair for the person of the request in
// another organization of theirs. The refresh token they had stops working.
func openOrganization(c fiber.Ctx, orgID, usedRefreshToken string) (map[string]any, error) {
	access, refresh, err := services.IssueAuthTokens(c.Context(), authz.From(c).UserID, orgID, middleware.SessionVersion(c))
	if err != nil {
		return nil, err
	}
	// The old token goes last, so that an error above does not sign the user out.
	services.RevokeRefreshToken(usedRefreshToken)
	return map[string]any{"access_token": access, "refresh_token": refresh, "token_type": "Bearer"}, nil
}

// SwitchOrganization opens another organization of the user and remembers it for the next sign-in.
// @Summary Switch organization
// @Description Get a token pair for another organization of the user. The refresh token in the body, if any, stops working
// @Tags organizations
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param request body switchRequest false "The refresh token to revoke"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/organizations/{organization_id}/switch [post]
func (h *OrganizationHandler) SwitchOrganization(c fiber.Ctx) error {
	orgID, err := webutil.UUIDParam(c, "organization_id")
	if err != nil {
		return err
	}
	refreshToken, err := usedRefreshToken(c)
	if err != nil {
		return err
	}

	if err := h.userQueries.SetLastOrganization(c.Context(), orgID, authz.From(c).UserID); err != nil {
		return queryFailure(c, err, "Organization not found", "Failed to switch organization")
	}
	pair, err := openOrganization(c, orgID, refreshToken)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Organization switched successfully", pair)
}

// RegisterRoutes registers all organization routes
func (h *OrganizationHandler) RegisterRoutes(router fiber.Router) {
	person := authz.Require(authz.ProfileManage)
	router.Post("", person, h.CreateOrganization)
	router.Get("", person, h.GetUserOrganizations)
	router.Post("/:organization_id/switch", person, h.SwitchOrganization)

	router.Get("/:organization_id", currentOrganization, authz.Require(authz.OrgRead), h.GetOrganization)
	router.Put("/:organization_id", currentOrganization, authz.Require(authz.OrgUpdate), h.UpdateOrganization)
	router.Delete("/:organization_id", currentOrganization, authz.Require(authz.OrgDelete), h.DeleteOrganization)
}
