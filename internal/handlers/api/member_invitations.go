package api

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// InviteMember sends an invitation to join the organization
// @Summary Invite member
// @Description Send invitation to join organization
// @Tags organizations
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param request body map[string]string true "Invitation data"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id}/members/invite [post]
func (h *MemberHandler) InviteMember(c fiber.Ctx) error {
	principal := authz.From(c)
	orgID := principal.OrgID

	// Get organization info for email
	org, err := h.organizationQueries.GetOrganization(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get organization")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get organization", nil)
	}

	if org == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Organization not found", nil)
	}

	// Parse request body
	var req map[string]string
	if err := c.Bind().JSON(&req); err != nil {
		log.Error().Err(err).Msg("Failed to parse invitation request")
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	email, hasEmail := req["email"]
	roleStr, hasRole := req["role"]

	if !hasEmail {
		return webutil.Response(c, fiber.StatusBadRequest, "Email is required", nil)
	}

	if !hasRole {
		return webutil.Response(c, fiber.StatusBadRequest, "Role is required", nil)
	}

	// Validate email (basic validation)
	if len(email) < 3 || len(email) > 255 {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid email format", nil)
	}

	// Validate role
	var role models.OrganizationRole
	switch roleStr {
	case string(models.OrganizationRoleAdmin):
		role = models.OrganizationRoleAdmin
	case string(models.OrganizationRoleMember):
		role = models.OrganizationRoleMember
	case string(models.OrganizationRoleViewer):
		role = models.OrganizationRoleViewer
	default:
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid role", nil)
	}

	if !canGiveRole(principal, role) {
		return webutil.Response(c, fiber.StatusForbidden, "Insufficient permissions to invite with this role", nil)
	}

	// Check if email is already invited (pending invitation)
	existingInvitations, err := h.organizationQueries.GetOrganizationInvitations(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to check existing invitations")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to check existing invitations", nil)
	}

	// Check if there's already a pending invitation for this email
	for _, inv := range existingInvitations {
		if inv.Email == email && inv.AcceptedAt == nil {
			return webutil.Response(c, fiber.StatusConflict, "An invitation has already been sent to this email", nil)
		}
	}

	// Create invitation
	invitation := &models.OrganizationInvitation{
		ID:             uuid.New().String(),
		OrganizationID: orgID,
		Email:          email,
		Role:           role,
		Token:          uuid.New().String(),                // In production, use crypto/rand
		ExpiresAt:      time.Now().Add(7 * 24 * time.Hour), // 7 days
		InvitedByID:    principal.UserID,
		CreatedAt:      time.Now(),
	}

	if err := h.organizationQueries.CreateOrganizationInvitation(c.Context(), invitation); err != nil {
		log.Error().
			Err(err).
			Str("organization_id", orgID).
			Str("email", email).
			Str("role", string(role)).
			Msg("Failed to create invitation")

		// Check for duplicate key error (PostgreSQL unique constraint violation)
		errStr := err.Error()
		if strings.Contains(errStr, "duplicate key") || strings.Contains(errStr, "unique constraint") || strings.Contains(errStr, "unique_org_email") {
			return webutil.Response(c, fiber.StatusConflict, "An invitation has already been sent to this email", nil)
		}

		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create invitation", nil)
	}

	// TODO: Send email invitation
	// For now, log the invitation details (email sending will be implemented when notification service is set up)
	log.Info().
		Str("organization_id", orgID).
		Str("email", email).
		Str("role", string(role)).
		Msg("Organization invitation created - email sending not yet implemented")

	// Return success response
	return webutil.Response(c, fiber.StatusCreated, "Invitation sent successfully", map[string]any{
		"invitation": map[string]any{
			"id":         invitation.ID,
			"email":      invitation.Email,
			"role":       string(invitation.Role),
			"expires_at": invitation.ExpiresAt.Format(time.RFC3339),
			"created_at": invitation.CreatedAt.Format(time.RFC3339),
		},
	})
}

// GetOrganizationInvitations returns pending invitations for an organization
// @Summary Get invitations
// @Description Get pending invitations for organization
// @Tags organizations
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id}/invitations [get]
func (h *MemberHandler) GetOrganizationInvitations(c fiber.Ctx) error {
	orgID := authz.From(c).OrgID

	// Get invitations
	invitations, err := h.organizationQueries.GetOrganizationInvitations(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get organization invitations")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get invitations", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Invitations retrieved successfully", map[string]any{
		"invitations": invitations,
	})
}

// RevokeInvitation revokes an invitation (admin/owner only)
// @Summary Revoke invitation
// @Description Revoke pending invitation (admin/owner permissions required)
// @Tags organizations
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param invitation_id path string true "Invitation ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/company/{organization_id}/invitations/{invitation_id} [delete]
func (h *MemberHandler) RevokeInvitation(c fiber.Ctx) error {
	orgID := authz.From(c).OrgID
	invitationID := c.Params("invitation_id")

	// Get all invitations to find the one to revoke
	invitations, err := h.organizationQueries.GetOrganizationInvitations(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get organization invitations")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get invitations", nil)
	}

	var targetInvitation *models.OrganizationInvitation
	for _, inv := range invitations {
		if inv.ID == invitationID {
			targetInvitation = &inv
			break
		}
	}

	if targetInvitation == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Invitation not found", nil)
	}

	// Revoke invitation (delete it)
	if err := h.organizationQueries.DeleteOrganizationInvitation(c.Context(), orgID, targetInvitation.Email); err != nil {
		log.Error().Err(err).Msg("Failed to revoke invitation")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to revoke invitation", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Invitation revoked successfully", nil)
}
