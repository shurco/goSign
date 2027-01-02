package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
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

var errLastOwner = webutil.NewError(fiber.StatusConflict, webutil.CodeLastOwner, "The organization needs an owner. Make another member an owner first")

// GetOrganizationMembers returns all members of the current organization
// @Summary Get organization members
// @Description Get all members of the organization of the token
// @Tags members
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/members [get]
func (h *MemberHandler) GetOrganizationMembers(c fiber.Ctx) error {
	members, err := h.organizationQueries.GetOrganizationMembers(c.Context(), authz.From(c).OrgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get organization members")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get members", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Members retrieved successfully", map[string]any{
		"members": members,
	})
}

// memberFailure answers a refused or failed change of a member.
func memberFailure(c fiber.Ctx, err error, failed string) error {
	switch {
	case errors.Is(err, queries.ErrMemberForbidden):
		return fiber.NewError(fiber.StatusForbidden, "Insufficient permissions to change this member")
	case errors.Is(err, queries.ErrLastOwner):
		return errLastOwner
	case errors.Is(err, queries.ErrPersonalOrganization):
		return errPersonalOrganization
	}
	return queryFailure(c, err, "Member not found", failed)
}

type memberRoleRequest struct {
	Role authz.Role `json:"role" validate:"required,oneof=owner admin member viewer"`
}

// UpdateMemberRole updates a member's role in the current organization
// @Summary Update member role
// @Description Update a member's role (administrators and owners). Only an owner gives or takes the roles of administrators and owners. The last owner answers 409 last_owner, the person of a personal organization 409 personal_organization
// @Tags members
// @Accept json
// @Produce json
// @Param member_id path string true "Member ID"
// @Param request body memberRoleRequest true "The new role"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/members/{member_id} [put]
func (h *MemberHandler) UpdateMemberRole(c fiber.Ctx) error {
	memberID, err := webutil.UUIDParam(c, "member_id")
	if err != nil {
		return err
	}
	var req memberRoleRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	principal := authz.From(c)
	err = h.organizationQueries.UpdateOrganizationMember(c.Context(), principal.OrgID, queries.MemberChange{
		ActorID:  principal.UserID,
		MemberID: memberID,
		Allowed: func(actor authz.Role, member models.OrganizationMember) bool {
			p := authz.Principal{Kind: authz.KindUser, Role: actor}
			return canGiveRole(p, req.Role) && canGiveRole(p, member.Role)
		},
	}, req.Role)
	if err != nil {
		return memberFailure(c, err, "Failed to update member role")
	}

	return webutil.Response(c, fiber.StatusOK, "Member role updated successfully", nil)
}

// RemoveOrganizationMember removes a member from the current organization.
// @Summary Remove member
// @Description Remove a member (administrators and owners). To leave the organization use /v1/members/leave. The last owner answers 409 last_owner, the person of a personal organization 409 personal_organization
// @Tags members
// @Produce json
// @Param member_id path string true "Member ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/members/{member_id} [delete]
func (h *MemberHandler) RemoveOrganizationMember(c fiber.Ctx) error {
	memberID, err := webutil.UUIDParam(c, "member_id")
	if err != nil {
		return err
	}

	principal := authz.From(c)
	err = h.organizationQueries.RemoveOrganizationMember(c.Context(), principal.OrgID, queries.MemberChange{
		ActorID:  principal.UserID,
		MemberID: memberID,
		Allowed: func(actor authz.Role, member models.OrganizationMember) bool {
			// Nobody removes themself here: that is /v1/members/leave
			return member.UserID != principal.UserID && canGiveRole(authz.Principal{Kind: authz.KindUser, Role: actor}, member.Role)
		},
	})
	if err != nil {
		return memberFailure(c, err, "Failed to remove member")
	}

	return webutil.Response(c, fiber.StatusOK, "Member removed successfully", nil)
}

type transferRequest struct {
	MemberID string `json:"member_id" validate:"required"`
}

// TransferOwnership gives the ownership of the current organization to another member
// @Summary Transfer ownership
// @Description The member becomes an owner and the owner who asks an administrator (owners only). A personal organization answers 409 personal_organization
// @Tags members
// @Accept json
// @Produce json
// @Param request body transferRequest true "The new owner"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/members/transfer [post]
func (h *MemberHandler) TransferOwnership(c fiber.Ctx) error {
	var req transferRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	if uuid.Validate(req.MemberID) != nil {
		return fiber.NewError(fiber.StatusNotFound, "Member not found")
	}

	principal := authz.From(c)
	if err := h.organizationQueries.TransferOwnership(c.Context(), principal.OrgID, principal.UserID, req.MemberID); err != nil {
		return memberFailure(c, err, "Failed to transfer the ownership")
	}

	log.Info().Str("organization_id", principal.OrgID).Str("user_id", principal.UserID).Str("member_id", req.MemberID).Msg("Ownership transferred")

	return webutil.Response(c, fiber.StatusOK, "Ownership transferred successfully", nil)
}

// LeaveOrganization takes the person of the request out of the current organization
// @Summary Leave organization
// @Description Leave the organization of the token. The last owner answers 409 last_owner, the person of a personal organization 409 personal_organization
// @Tags members
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/members/leave [post]
func (h *MemberHandler) LeaveOrganization(c fiber.Ctx) error {
	principal := authz.From(c)
	if err := h.organizationQueries.LeaveOrganization(c.Context(), principal.OrgID, principal.UserID); err != nil {
		return memberFailure(c, err, "Failed to leave the organization")
	}
	return webutil.Response(c, fiber.StatusOK, "You have left the organization", nil)
}

// RegisterRoutes registers all member routes
func (h *MemberHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.MemberManage)

	router.Get("", authz.Require(authz.MemberRead), h.GetOrganizationMembers)
	router.Put("/:member_id", manage, h.UpdateMemberRole)
	router.Delete("/:member_id", manage, h.RemoveOrganizationMember)
	router.Post("/transfer", authz.Require(authz.OrgTransfer), h.TransferOwnership)
	router.Post("/leave", authz.Require(authz.ProfileManage), h.LeaveOrganization)

	// Invitations
	router.Get("/invitations", manage, h.GetOrganizationInvitations)
	router.Post("/invitations", manage, h.InviteMember)
	router.Delete("/invitations/:invitation_id", manage, h.RevokeInvitation)
}
