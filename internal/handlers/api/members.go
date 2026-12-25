package api

import (
	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// MemberHandler handles organization member-related requests
type MemberHandler struct {
	organizationQueries *queries.OrganizationQueries
}

// NewMemberHandler creates a new member handler
func NewMemberHandler(organizationQueries *queries.OrganizationQueries) *MemberHandler {
	return &MemberHandler{
		organizationQueries: organizationQueries,
	}
}

// canGiveRole reports whether the principal may give the role to a member or take it away.
func canGiveRole(p authz.Principal, role authz.Role) bool {
	if role == authz.RoleOwner || role == authz.RoleAdmin {
		return p.Can(authz.AdminManage)
	}
	return p.Can(authz.MemberManage)
}

// GetOrganizationMembers returns all members of an organization
// @Summary Get organization members
// @Description Get all members of an organization
// @Tags organizations
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id}/members [get]
func (h *MemberHandler) GetOrganizationMembers(c fiber.Ctx) error {
	orgID := authz.From(c).OrgID

	// Get members
	members, err := h.organizationQueries.GetOrganizationMembers(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get organization members")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get members", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Members retrieved successfully", map[string]any{
		"members": members,
	})
}

// UpdateMemberRole updates a member's role in an organization
// @Summary Update member role
// @Description Update a member's role (admin/owner permissions required)
// @Tags organizations
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param member_id path string true "Member ID"
// @Param request body map[string]string true "Role update data"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id}/members/{member_id}/role [put]
func (h *MemberHandler) UpdateMemberRole(c fiber.Ctx) error {
	principal := authz.From(c)
	orgID := principal.OrgID
	memberID := c.Params("member_id")

	// Parse request body
	var req map[string]string
	if err := c.Bind().JSON(&req); err != nil {
		log.Error().Err(err).Msg("Failed to parse role update request")
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	roleStr, exists := req["role"]
	if !exists {
		return webutil.Response(c, fiber.StatusBadRequest, "Role is required", nil)
	}

	// Validate role
	var newRole models.OrganizationRole
	switch roleStr {
	case string(models.OrganizationRoleOwner):
		newRole = models.OrganizationRoleOwner
	case string(models.OrganizationRoleAdmin):
		newRole = models.OrganizationRoleAdmin
	case string(models.OrganizationRoleMember):
		newRole = models.OrganizationRoleMember
	case string(models.OrganizationRoleViewer):
		newRole = models.OrganizationRoleViewer
	default:
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid role", nil)
	}

	// Get member to update
	members, err := h.organizationQueries.GetOrganizationMembers(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get organization members")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get members", nil)
	}

	var targetMember *models.OrganizationMember
	for _, member := range members {
		if member.ID == memberID {
			targetMember = &member
			break
		}
	}

	if targetMember == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Member not found", nil)
	}

	// Cannot change owner's role
	if targetMember.Role == models.OrganizationRoleOwner {
		return webutil.Response(c, fiber.StatusForbidden, "Cannot change organization owner's role", nil)
	}

	if !canGiveRole(principal, newRole) || !canGiveRole(principal, targetMember.Role) {
		return webutil.Response(c, fiber.StatusForbidden, "Insufficient permissions to update this role", nil)
	}

	// Update member role
	if err := h.organizationQueries.UpdateOrganizationMember(c.Context(), orgID, targetMember.UserID, newRole); err != nil {
		log.Error().Err(err).Msg("Failed to update member role")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to update member role", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Member role updated successfully", nil)
}

// RemoveOrganizationMember removes a member from an organization
// @Summary Remove member
// @Description Remove a member from organization (admin/owner permissions required)
// @Tags organizations
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param member_id path string true "Member ID"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id}/members/{member_id} [delete]
func (h *MemberHandler) RemoveOrganizationMember(c fiber.Ctx) error {
	principal := authz.From(c)
	orgID := principal.OrgID
	memberID := c.Params("member_id")

	// Get all members to find target member
	members, err := h.organizationQueries.GetOrganizationMembers(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get organization members")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get members", nil)
	}

	var targetMember *models.OrganizationMember
	for _, member := range members {
		if member.ID == memberID {
			targetMember = &member
			break
		}
	}

	if targetMember == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Member not found", nil)
	}

	// Cannot remove owner
	if targetMember.Role == models.OrganizationRoleOwner {
		return webutil.Response(c, fiber.StatusForbidden, "Cannot remove organization owner", nil)
	}

	// Cannot remove self
	if targetMember.UserID == principal.UserID {
		return webutil.Response(c, fiber.StatusForbidden, "Cannot remove yourself from organization", nil)
	}

	if !canGiveRole(principal, targetMember.Role) {
		return webutil.Response(c, fiber.StatusForbidden, "Insufficient permissions to remove this member", nil)
	}

	// Remove member
	if err := h.organizationQueries.RemoveOrganizationMember(c.Context(), orgID, targetMember.UserID); err != nil {
		log.Error().Err(err).Msg("Failed to remove organization member")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to remove member", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Member removed successfully", nil)
}

// RegisterRoutes registers all member routes
func (h *MemberHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.MemberManage)

	// Member management
	router.Get("/:organization_id/members", middleware.PathOrganization, authz.Require(authz.MemberRead), h.GetOrganizationMembers)
	router.Put("/:organization_id/members/:member_id/role", middleware.PathOrganization, manage, h.UpdateMemberRole)
	router.Delete("/:organization_id/members/:member_id", middleware.PathOrganization, manage, h.RemoveOrganizationMember)

	// Invitations
	router.Post("/:organization_id/members/invite", middleware.PathOrganization, manage, h.InviteMember)
	router.Get("/:organization_id/invitations", middleware.PathOrganization, manage, h.GetOrganizationInvitations)
	router.Delete("/:organization_id/invitations/:invitation_id", middleware.PathOrganization, manage, h.RevokeInvitation)
}
