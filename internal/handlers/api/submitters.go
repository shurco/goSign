package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services/submission"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// SubmitterHandler handles requests to submitters
type SubmitterHandler struct {
	repo              *queries.SubmissionRepository
	submissionService *submission.Service
}

// NewSubmitterHandler creates new handler
func NewSubmitterHandler(repo *queries.SubmissionRepository, submissionService *submission.Service) *SubmitterHandler {
	return &SubmitterHandler{repo: repo, submissionService: submissionService}
}

// Get returns a submitter of a document of the organization
// @Summary Get submitter by ID
// @Description Returns a submitter of the organization. The slug of the signing link is only for those who may create documents.
// @Tags submitters
// @Produce json
// @Param id path string true "Submitter ID"
// @Success 200 {object} models.Submitter
// @Failure 404 {object} map[string]any
// @Router /v1/submitters/{id} [get]
func (h *SubmitterHandler) Get(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}

	principal := authz.From(c)
	item, err := h.repo.GetSubmitter(c.Context(), principal.OrgID, id)
	if err != nil {
		return queryFailure(c, err, "Submitter not found", "Failed to retrieve submitter")
	}

	// The outer slug hides the one of the model. It is all that a person needs to sign.
	answer := struct {
		*models.Submitter
		Slug string `json:"slug,omitempty"`
	}{Submitter: item}
	if principal.Can(authz.DocumentWrite) {
		answer.Slug = item.Slug
	}

	return webutil.Response(c, fiber.StatusOK, "submitter", answer)
}

// ResendRequest request body for resending
type ResendRequest struct {
	SubmitterID string `json:"submitter_id" validate:"required"`
}

// Resend resends invitation to submitter
// @Summary Resend invitation
// @Description Emails the link to the signer again, in the background and once a minute at most. Errors: 409 the signer has finished or has no email address, 503 email_not_configured
// @Tags submitters
// @Accept json
// @Produce json
// @Param body body ResendRequest true "Resend request"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /v1/submitters/resend [post]
func (h *SubmitterHandler) Resend(c fiber.Ctx) error {
	var req ResendRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.SubmitterID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "submitter_id is required", nil)
	}

	// Get submitter
	orgID := authz.From(c).OrgID
	submitter, err := h.repo.GetSubmitter(c.Context(), orgID, req.SubmitterID)
	if err != nil {
		return queryFailure(c, err, "Submitter not found", "Failed to retrieve submitter")
	}

	// Check if already completed or declined
	if submitter.Status == models.SubmitterStatusCompleted {
		return webutil.Response(c, fiber.StatusConflict, "Cannot resend to completed submitter", nil)
	}
	if submitter.Status == models.SubmitterStatusDeclined {
		return webutil.Response(c, fiber.StatusConflict, "Cannot resend to declined submitter", nil)
	}

	if !mail.Ready(c.Context()) {
		return errEmailNotConfigured
	}

	// Resend invitation via submission service
	err = h.submissionService.ResendInvitation(c.Context(), orgID, req.SubmitterID)
	if errors.Is(err, submission.ErrNoEmail) {
		return errNoSignerEmail
	}
	if err != nil {
		log.Error().Err(err).Str("submitter_id", req.SubmitterID).Msg("Failed to resend invitation")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to resend invitation", nil)
	}

	log.Info().Str("submitter_id", req.SubmitterID).Msg("Invitation resent")

	return webutil.Response(c, fiber.StatusOK, "invitation_resent", map[string]any{
		"submitter_id": req.SubmitterID,
		"status":       "resent",
	})
}

// RegisterRoutes registers all routes for submitters
func (h *SubmitterHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/:id", authz.Require(authz.DocumentRead), h.Get)
	router.Post("/resend", authz.Require(authz.DocumentWrite), h.Resend)
}
