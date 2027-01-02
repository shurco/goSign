package api

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const invitationTTL = 7 * 24 * time.Hour // the email names it too

var invitationsPerOrganization = middleware.Limit{Name: "invite", Max: 50, Window: time.Hour}

var errInvitationRole = fiber.NewError(fiber.StatusForbidden, "Only an owner changes the invitation of an administrator")

// mayChangeInvitation tells whether the principal may revoke or replace an invitation with the role.
func mayChangeInvitation(p authz.Principal) func(authz.Role) bool {
	return func(role authz.Role) bool { return canGiveRole(p, role) }
}

type inviteRequest struct {
	Email string     `json:"email" validate:"required,email,max=255"`
	Role  authz.Role `json:"role" validate:"required,oneof=admin member viewer"`
}

// InviteMember sends an invitation to join the organization
// @Summary Invite member
// @Description Email a link to the current organization. Administrators invite members and viewers, only an owner invites administrators and changes their invitations. The link stops working if the inviter may not give its role any more. An address can be invited again: the new link replaces the old one. The email goes out in the background, once a minute at most for an address. Errors: 409 already_member, 429 rate_limited after 50 invitations of the organization in an hour, 503 email_not_configured. After an error nothing is stored
// @Tags members
// @Accept json
// @Produce json
// @Param request body inviteRequest true "Who is invited"
// @Success 201 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 429 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /v1/members/invitations [post]
func (h *MemberHandler) InviteMember(c fiber.Ctx) error {
	var req inviteRequest
	if err := webutil.BindJSON(c, &req, func() { req.Email = strings.TrimSpace(req.Email) }); err != nil {
		return err
	}

	principal := authz.From(c)
	if !canGiveRole(principal, req.Role) {
		return fiber.NewError(fiber.StatusForbidden, "Insufficient permissions to invite with this role")
	}
	if err := mail.Require(c.Context()); err != nil {
		return err
	}

	isMember, err := h.organizationQueries.HasMember(c.Context(), principal.OrgID, req.Email)
	if err != nil {
		return queryFailure(c, err, "Organization not found", "Failed to check the members")
	}
	if isMember {
		return webutil.NewError(fiber.StatusConflict, webutil.CodeAlreadyMember, "This person is already a member of the organization")
	}

	if err := invitationsPerOrganization.Take(c, principal.OrgID); err != nil {
		return err
	}

	invitation := &models.OrganizationInvitation{
		Email:       req.Email,
		Role:        req.Role,
		ExpiresAt:   time.Now().Add(invitationTTL),
		InvitedByID: principal.UserID,
	}
	err = h.organizationQueries.CreateOrganizationInvitation(c.Context(), principal.OrgID, invitation, mayChangeInvitation(principal), func(tx queries.Querier) error {
		return jobs.Enqueue(c.Context(), tx, jobs.KindInvite, jobs.Invite{InvitationID: invitation.ID}, time.Time{})
	})
	if errors.Is(err, queries.ErrMemberForbidden) {
		return errInvitationRole
	}
	if err != nil {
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
// @Description Revoke pending invitation (administrators and owners, only an owner revokes one of an administrator). The link stops working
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
	principal := authz.From(c)
	err = h.organizationQueries.DeleteOrganizationInvitation(c.Context(), principal.OrgID, invitationID, mayChangeInvitation(principal))
	if errors.Is(err, queries.ErrMemberForbidden) {
		return errInvitationRole
	}
	if err != nil {
		return queryFailure(c, err, "Invitation not found", "Failed to revoke invitation")
	}
	return webutil.Response(c, fiber.StatusOK, "Invitation revoked successfully", nil)
}
