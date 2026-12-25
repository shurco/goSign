package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// MemberHandler handles organization member-related requests
type MemberHandler struct {
	organizationQueries *queries.OrganizationQueries
	mailer              InvitationMailer
}

// NewMemberHandler creates a new member handler
func NewMemberHandler(organizationQueries *queries.OrganizationQueries, mailer InvitationMailer) *MemberHandler {
	return &MemberHandler{
		organizationQueries: organizationQueries,
		mailer:              mailer,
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
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	if err := webutil.ValidateStruct(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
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

// RemoveOrganizationMember removes a member from the current organization. Everybody may leave it.
// @Summary Remove member or leave
// @Description Remove a member (administrators and owners), or leave the organization with the own member id. The last owner answers 409 last_owner, the person of a personal organization 409 personal_organization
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
			return member.UserID == principal.UserID || canGiveRole(authz.Principal{Kind: authz.KindUser, Role: actor}, member.Role)
		},
	})
	if err != nil {
		return memberFailure(c, err, "Failed to remove member")
	}

	return webutil.Response(c, fiber.StatusOK, "Member removed successfully", nil)
}

// RegisterRoutes registers all member routes
func (h *MemberHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.MemberManage)

	router.Get("", authz.Require(authz.MemberRead), h.GetOrganizationMembers)
	router.Put("/:member_id", manage, h.UpdateMemberRole)
	router.Delete("/:member_id", authz.Require(authz.ProfileManage), h.RemoveOrganizationMember) // a person may leave, the handler checks the rest

	// Invitations
	router.Get("/invitations", manage, h.GetOrganizationInvitations)
	router.Post("/invitations", manage, h.InviteMember)
	router.Delete("/invitations/:invitation_id", manage, h.RevokeInvitation)
}
