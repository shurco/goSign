package api

import (
	"fmt"
	"slices"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/handlers/requires"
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
// @Description Emails the signers whose turn it is and changes the status to in_progress. The emails go out in the background, once a minute at most for a signer. Errors: 409 document_closed if nobody can sign any more, 409 no signer has an email address, 503 email_not_configured. After an error nothing is changed
// @Tags submissions
// @Accept json
// @Produce json
// @Param body body SendRequest true "Send request"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /v1/submissions/send [post]
func (h *SubmissionHandler) Send(c fiber.Ctx) error {
	var req SendRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.SubmissionID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "submission_id is required", nil)
	}

	orgID := authz.From(c).OrgID
	if _, err := h.repo.GetSubmission(c.Context(), orgID, req.SubmissionID); err != nil {
		return queryFailure(c, err, "Submission not found", "Failed to retrieve submission")
	}
	if err := requires.Email(c.Context()); err != nil {
		return err
	}
	if err := h.submissionService.Send(c.Context(), orgID, req.SubmissionID); err != nil {
		return sendFailure(c, fmt.Errorf("submission %s: %w", req.SubmissionID, err), "Submission not found", "Failed to send submission")
	}

	return webutil.Response(c, fiber.StatusOK, "submission_sent", map[string]any{
		"submission_id": req.SubmissionID,
		"status":        "sent",
	})
}

// BulkCreateRequest request body for bulk creation
type BulkCreateRequest struct {
	TemplateID string              `json:"template_id" validate:"required"`
	Submitters []SubmitterBulkData `json:"submitters" validate:"required,min=1,dive"`
}

// SubmitterBulkData submitter data for bulk operation
type SubmitterBulkData struct {
	Name  string            `json:"name" validate:"required"`
	Email string            `json:"email,omitempty" validate:"omitempty,email"`
	Phone string            `json:"phone,omitempty"`
	Data  map[string]string `json:"data,omitempty"` // additional data for filling
}

// BulkCreate bulk creation submissions
// @Summary Bulk create submissions
// @Description Creates a document of the template for each person and emails the link to everybody who has an address. A document and its email exist only together: if one person fails, the others still get theirs, and failed_rows has the indexes of the failed ones, from 0. Error 400 names the wrong field and its row. Error 503 email_not_configured: somebody has an address, and nothing is created
// @Tags submissions
// @Accept json
// @Produce json
// @Param body body BulkCreateRequest true "Bulk create request"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /v1/submissions/bulk [post]
func (h *SubmissionHandler) BulkCreate(c fiber.Ctx) error {
	var req BulkCreateRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if err := webutil.ValidateStruct(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	hasEmail := slices.ContainsFunc(req.Submitters, func(s SubmitterBulkData) bool { return s.Email != "" })
	if hasEmail {
		if err := requires.Email(c.Context()); err != nil {
			return err
		}
	}

	principal := authz.From(c)

	// Create submissions for each submitter
	createdIDs := make([]string, 0, len(req.Submitters))
	failedRows := []int{}
	for i, submitterData := range req.Submitters {
		sub, err := h.submissionService.CreateAndSend(c.Context(), principal.OrgID, submission.CreateSubmissionInput{
			TemplateID:  req.TemplateID,
			CreatedByID: principal.UserID,
			Submitter: submission.SubmitterInput{
				Name:  submitterData.Name,
				Email: submitterData.Email,
				Phone: submitterData.Phone,
			},
		})
		if len(createdIDs) == 0 && isNotFound(err) { // the first insert checks the template
			return webutil.Response(c, fiber.StatusNotFound, "Template not found", nil)
		}
		if err != nil {
			log.Error().Err(err).Int("row", i).Msg("Failed to create submission in bulk")
			failedRows = append(failedRows, i)
			continue // continue with others
		}

		createdIDs = append(createdIDs, sub.ID)
	}

	return webutil.Response(c, fiber.StatusOK, "bulk_created", map[string]any{
		"total_requested": len(req.Submitters),
		"total_created":   len(createdIDs),
		"submission_ids":  createdIDs,
		"failed_rows":     failedRows,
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
// @Router /v1/submissions/expire [post]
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
