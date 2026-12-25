package api

import (
	"fmt"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// DownloadCompletedDocument downloads the final PDF for a completed submission.
// Every member of the organization that may read documents can download it.
//
// @Summary Download completed document
// @Description Downloads the completed PDF document for a submission of the organization. The submission must be fully completed.
// @Tags signing-links
// @Produce application/pdf
// @Param submission_id path string true "Submission ID"
// @Success 200 {file} file
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/signing-links/{submission_id}/document [get]
func (h *SigningLinkHandler) DownloadCompletedDocument(c fiber.Ctx) error {
	submissionID, err := webutil.UUIDParam(c, "submission_id")
	if err != nil {
		return err
	}
	if h.completedDoc == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Document builder not configured", nil)
	}

	// Ensure the submission belongs to the organization. The id of the database names the file.
	err = h.pool.QueryRow(c.Context(), `SELECT id FROM submission WHERE id = $1 AND organization_id = $2`,
		submissionID, authz.From(c).OrgID).Scan(&submissionID)
	if err != nil {
		return webutil.Response(c, fiber.StatusNotFound, "Submission not found", nil)
	}

	isDone, err := h.completedDoc.IsSubmissionFullyCompleted(c.Context(), submissionID)
	if err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to check completion", nil)
	}
	if !isDone {
		return webutil.Response(c, fiber.StatusConflict, "Submission not completed yet", nil)
	}

	path, err := h.completedDoc.EnsureCompletedPDF(c.Context(), submissionID)
	if err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to build completed document", map[string]any{"error": err.Error()})
	}

	return c.Download(path, fmt.Sprintf("submission_%s.pdf", submissionID))
}
