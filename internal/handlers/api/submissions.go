package api

import (
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services/submission"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// SubmissionHandler handles requests to submissions
type SubmissionHandler struct {
	repo              *queries.SubmissionRepository
	submissionService *submission.Service
}

// NewSubmissionHandler creates new handler
func NewSubmissionHandler(repo *queries.SubmissionRepository, submissionService *submission.Service) *SubmissionHandler {
	return &SubmissionHandler{repo: repo, submissionService: submissionService}
}

// Get returns a submission of the organization
// @Summary Get submission by ID
// @Tags submissions
// @Produce json
// @Param id path string true "Submission ID"
// @Success 200 {object} models.Submission
// @Failure 404 {object} map[string]any
// @Router /v1/submissions/{id} [get]
func (h *SubmissionHandler) Get(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}

	item, err := h.repo.GetSubmission(c.Context(), authz.From(c).OrgID, id)
	if err != nil {
		return queryFailure(c, err, "Submission not found", "Failed to retrieve submission")
	}

	return webutil.Response(c, fiber.StatusOK, "submission", item)
}

// SendRequest request body for sending submission
type SendRequest struct {
	SubmissionID string `json:"submission_id" validate:"required"`
}

// Send sends invitations to submitters
// @Summary Send submission invitations
// @Description Sends invitations to all submitters and changes submission status to in_progress
// @Tags submissions
// @Accept json
// @Produce json
// @Param body body SendRequest true "Send request"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /api/submissions/send [post]
func (h *SubmissionHandler) Send(c fiber.Ctx) error {
	var req SendRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.SubmissionID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "submission_id is required", nil)
	}

	if err := h.submissionService.Send(c.Context(), authz.From(c).OrgID, req.SubmissionID); err != nil {
		return queryFailure(c, fmt.Errorf("submission %s: %w", req.SubmissionID, err), "Submission not found", "Failed to send submission")
	}

	return webutil.Response(c, fiber.StatusOK, "submission_sent", map[string]any{
		"submission_id": req.SubmissionID,
		"status":        "sent",
	})
}

// BulkCreateRequest request body for bulk creation
type BulkCreateRequest struct {
	TemplateID  string              `json:"template_id" validate:"required"`
	SigningMode models.SigningMode  `json:"signing_mode,omitempty"`
	Submitters  []SubmitterBulkData `json:"submitters" validate:"required,min=1"`
}

// SubmitterBulkData submitter data for bulk operation
type SubmitterBulkData struct {
	Name  string            `json:"name" validate:"required"`
	Email string            `json:"email" validate:"required,email"`
	Phone string            `json:"phone,omitempty"`
	Data  map[string]string `json:"data,omitempty"` // additional data for filling
}

// BulkCreate bulk creation submissions
// @Summary Bulk create submissions
// @Description Creates multiple submissions from a single template
// @Tags submissions
// @Accept json
// @Produce json
// @Param body body BulkCreateRequest true "Bulk create request"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /api/submissions/bulk [post]
func (h *SubmissionHandler) BulkCreate(c fiber.Ctx) error {
	var req BulkCreateRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.TemplateID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "template_id is required", nil)
	}

	if len(req.Submitters) == 0 {
		return webutil.Response(c, fiber.StatusBadRequest, "at least one submitter is required", nil)
	}

	principal := authz.From(c)

	// Create submissions for each submitter
	createdIDs := make([]string, 0, len(req.Submitters))
	for _, submitterData := range req.Submitters {
		// Create submission
		input := submission.CreateSubmissionInput{
			TemplateID:  req.TemplateID,
			CreatedByID: principal.UserID,
			SigningMode: req.SigningMode,
			Submitters: []submission.SubmitterInput{
				{
					Name:  submitterData.Name,
					Email: submitterData.Email,
					Phone: submitterData.Phone,
				},
			},
		}

		sub, err := h.submissionService.Create(c.Context(), principal.OrgID, input)
		if len(createdIDs) == 0 && isNotFound(err) { // the first insert checks the template
			return webutil.Response(c, fiber.StatusNotFound, "Template not found", nil)
		}
		if err != nil {
			log.Error().Err(err).Msg("Failed to create submission in bulk")
			continue // continue with others
		}

		// Send immediately
		if err := h.submissionService.Send(c.Context(), principal.OrgID, sub.ID); err != nil {
			log.Error().Err(err).Str("submission_id", sub.ID).Msg("Failed to send submission in bulk")
		}

		createdIDs = append(createdIDs, sub.ID)
	}

	return webutil.Response(c, fiber.StatusOK, "bulk_created", map[string]any{
		"total_requested": len(req.Submitters),
		"total_created":   len(createdIDs),
		"submission_ids":  createdIDs,
	})
}

// ExpireRequest request body for expiring submission
type ExpireRequest struct {
	SubmissionID string `json:"submission_id" validate:"required"`
}

// Expire marks submission as expired
// @Summary Expire submission
// @Description Marks a submission as expired
// @Tags submissions
// @Accept json
// @Produce json
// @Param body body ExpireRequest true "Expire request"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /api/submissions/expire [post]
func (h *SubmissionHandler) Expire(c fiber.Ctx) error {
	var req ExpireRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.SubmissionID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "submission_id is required", nil)
	}

	if err := h.submissionService.Expire(c.Context(), authz.From(c).OrgID, req.SubmissionID); err != nil {
		return queryFailure(c, fmt.Errorf("submission %s: %w", req.SubmissionID, err), "Submission not found", "Failed to expire submission")
	}

	return webutil.Response(c, fiber.StatusOK, "submission_expired", map[string]any{
		"submission_id": req.SubmissionID,
		"status":        "expired",
	})
}

// RegisterRoutes registers all routes for submissions
func (h *SubmissionHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/:id", authz.Require(authz.DocumentRead), h.Get)

	// Specific business operations
	write := authz.Require(authz.DocumentWrite)
	router.Post("/send", write, h.Send)
	router.Post("/bulk", write, h.BulkCreate)
	router.Post("/expire", write, h.Expire)
}
