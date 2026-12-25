package api

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

const invitationTTL = 7 * 24 * time.Hour // the email names it too

// InvitationMailer sends the link of an invitation.
type InvitationMailer interface {
	Ready() bool
	SendInvitation(email, orgName, token string) error
}

type inviteRequest struct {
	Email string     `json:"email" validate:"required,email,max=255"`
	Role  authz.Role `json:"role" validate:"required,oneof=admin member viewer"`
}

// InviteMember sends an invitation to join the organization
// @Summary Invite member
// @Description Email a link to the current organization. Administrators invite members and viewers, only an owner invites administrators. An address can be invited again: the new link replaces the old one. Errors: 409 already_member, 502 if the mail server refuses the email, 503 email_not_configured. After an error nothing is stored
// @Tags members
// @Accept json
// @Produce json
// @Param request body inviteRequest true "Who is invited"
// @Success 201 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Failure 502 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /v1/members/invitations [post]
func (h *MemberHandler) InviteMember(c fiber.Ctx) error {
	var req inviteRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if err := webutil.ValidateStruct(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	principal := authz.From(c)
	if !canGiveRole(principal, req.Role) {
		return fiber.NewError(fiber.StatusForbidden, "Insufficient permissions to invite with this role")
	}
	if !h.mailer.Ready() {
		return webutil.NewError(fiber.StatusServiceUnavailable, webutil.CodeEmailNotConfigured, "Email is not configured. Contact the administrator.")
	}

	isMember, err := h.organizationQueries.HasMember(c.Context(), principal.OrgID, req.Email)
	if err != nil {
		return queryFailure(c, err, "Organization not found", "Failed to check the members")
	}
	if isMember {
		return webutil.NewError(fiber.StatusConflict, webutil.CodeAlreadyMember, "This person is already a member of the organization")
	}
	org, err := h.organizationQueries.GetOrganization(c.Context(), principal.OrgID)
	if err != nil {
		return queryFailure(c, err, "Organization not found", "Failed to get organization")
	}
	if org == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Organization not found", nil)
	}

	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // never fails
	invitation := &models.OrganizationInvitation{
		Email:       req.Email,
		Role:        req.Role,
		Token:       hex.EncodeToString(raw),
		ExpiresAt:   time.Now().Add(invitationTTL),
		InvitedByID: principal.UserID,
	}

	// First the email: an invitation that nobody has got must not be in the list, and an earlier
	// link must not stop working because of it.
	if err := h.mailer.SendInvitation(invitation.Email, org.Name, invitation.Token); err != nil {
		log.Error().Err(err).Str("organization_id", principal.OrgID).Msg("Failed to send invitation")
		return fiber.NewError(fiber.StatusBadGateway, "The email could not be sent, so nobody was invited. Try again later.")
	}
	if err := h.organizationQueries.CreateOrganizationInvitation(c.Context(), principal.OrgID, invitation); err != nil {
		return queryFailure(c, err, "Organization not found", "Failed to create invitation")
	}

	return webutil.Response(c, fiber.StatusCreated, "Invitation sent successfully", map[string]any{
		"invitation": invitation,
	})
}

// GetOrganizationInvitations returns pending invitations for an organization
// @Summary Get invitations
// @Description Get pending invitations for organization
// @Tags members
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/members/invitations [get]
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
// @Description Revoke pending invitation (admin/owner permissions required). The link stops working
// @Tags members
// @Produce json
// @Param invitation_id path string true "Invitation ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/members/invitations/{invitation_id} [delete]
func (h *MemberHandler) RevokeInvitation(c fiber.Ctx) error {
	invitationID, err := webutil.UUIDParam(c, "invitation_id")
	if err != nil {
		return err
	}
	if err := h.organizationQueries.DeleteOrganizationInvitation(c.Context(), authz.From(c).OrgID, invitationID); err != nil {
		return queryFailure(c, err, "Invitation not found", "Failed to revoke invitation")
	}
	return webutil.Response(c, fiber.StatusOK, "Invitation revoked successfully", nil)
}
