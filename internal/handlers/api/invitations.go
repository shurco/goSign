package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// InvitationHandler is for the person who has got an invitation. The token from the email is in
// the body, never in the path: a log would keep it there.
type InvitationHandler struct {
	organizationQueries *queries.OrganizationQueries
}

type invitationRequest struct {
	Token string `json:"token" validate:"required"`
	switchRequest
}

func readInvitationRequest(c fiber.Ctx) (invitationRequest, error) {
	var req invitationRequest
	if err := c.Bind().JSON(&req); err != nil {
		return req, fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	if err := webutil.ValidateStruct(&req); err != nil {
		return req, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	return req, nil
}

// NewInvitationHandler creates a new invitation handler
func NewInvitationHandler(organizationQueries *queries.OrganizationQueries) *InvitationHandler {
	return &InvitationHandler{
		organizationQueries: organizationQueries,
	}
}

// invitationFailure answers a refused or failed request with the token of an invitation.
func invitationFailure(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, queries.ErrInvitationInvalid):
		return webutil.NewError(fiber.StatusNotFound, webutil.CodeInvitationInvalid, "The invitation has expired, was revoked or is already used")
	case errors.Is(err, queries.ErrInvitationEmailMismatch):
		return webutil.NewError(fiber.StatusForbidden, webutil.CodeInvitationEmailMismatch, "The invitation was sent to another email address")
	}
	return queryFailure(c, err, "Invitation not found", "Failed to process invitation")
}

// AcceptInvitation makes the person a member of the organization and opens it.
// @Summary Accept invitation
// @Description Enter the organization that the invitation is for, with the address it was sent to. Returns a token pair for the organization; the refresh token in the body, if any, stops working. Who is a member already keeps the role, and already_member is true. Without tokens in the answer the person is a member too, but has to sign in again. Errors: 403 invitation_email_mismatch, 404 invitation_invalid
// @Tags invitations
// @Accept json
// @Produce json
// @Param request body invitationRequest true "Invitation token, and the refresh token to revoke"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/invitations/accept [post]
func (h *InvitationHandler) AcceptInvitation(c fiber.Ctx) error {
	req, err := readInvitationRequest(c)
	if err != nil {
		return err
	}

	accepted, err := h.organizationQueries.AcceptOrganizationInvitation(c.Context(), req.Token, authz.From(c).UserID)
	if err != nil {
		return invitationFailure(c, err)
	}

	data, err := openOrganization(c, accepted.OrganizationID, req.RefreshToken)
	if err != nil {
		// The person is a member already and the link is used up, so an error would be wrong.
		log.Error().Err(err).Str("organization_id", accepted.OrganizationID).Msg("Failed to open the organization of an accepted invitation")
		data = map[string]any{}
	}
	data["organization_id"] = accepted.OrganizationID
	data["already_member"] = accepted.AlreadyMember
	return webutil.Response(c, fiber.StatusOK, "Invitation accepted successfully", data)
}

// GetInvitationDetails shows the invitation to who has the link
// @Summary Get invitation details
// @Description Get the organization, the role, the name of the inviter and the invited address by the token. 404 invitation_invalid if the link does not work any more
// @Tags invitations
// @Accept json
// @Produce json
// @Param request body invitationRequest true "Invitation token"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/invitations/preview [post]
func (h *InvitationHandler) GetInvitationDetails(c fiber.Ctx) error {
	req, err := readInvitationRequest(c)
	if err != nil {
		return err
	}
	details, err := h.organizationQueries.GetOrganizationInvitation(c.Context(), req.Token)
	if err != nil {
		return invitationFailure(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "Invitation details retrieved", details)
}

// RegisterRoutes registers all invitation routes
func (h *InvitationHandler) RegisterRoutes(router fiber.Router) {
	router.Post("/preview", h.GetInvitationDetails) // public, no auth required
	router.Post("/accept", authz.Require(authz.ProfileManage), h.AcceptInvitation)
}
