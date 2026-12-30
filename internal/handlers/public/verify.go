package handlers

import (
	"errors"
	"io"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/netguard"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/pdf/verify"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// revocationTimeout is for one request to an authority. Its address is in the certificate of the file.
const revocationTimeout = 10 * time.Second

// VerifyHandler checks the signatures of files that visitors send.
type VerifyHandler struct {
	trust  *queries.TrustQueries
	engine *engine.Engine
}

// NewVerifyHandler creates a handler that checks signatures.
func NewVerifyHandler(trust *queries.TrustQueries, e *engine.Engine) *VerifyHandler {
	return &VerifyHandler{trust: trust, engine: e}
}

// PDF checks a file
// @Summary Check the signatures of a PDF
// @Description Tells whether the file is unchanged since it was signed, and who signed it. The file is not stored.
// @Tags verify
// @Accept multipart/form-data
// @Produce json
// @Param document formData file true "PDF, at most 50 MB"
// @Success 200 {object} verify.Report
// @Failure 413 {object} map[string]any "pdf_too_large"
// @Failure 422 {object} map[string]any "pdf_damaged"
// @Router /v1/verify/pdf [post]
func (h *VerifyHandler) PDF(c fiber.Ctx) error {
	header, err := c.FormFile("document")
	if err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "document is required", nil)
	}
	file, err := header.Open()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	roots, err := h.trust.Roots(c.Context())
	if err != nil {
		return err
	}

	report, err := verify.Document(c.Context(), data, verify.Options{
		Roots: roots, HTTP: netguard.Client(netguard.Public, revocationTimeout), Now: time.Now(), Engine: h.engine,
	})
	switch {
	case errors.Is(err, verify.ErrTooLarge):
		return webutil.NewError(fiber.StatusRequestEntityTooLarge, webutil.CodePDFTooLarge, "The file is too large or too complex to check")
	case errors.Is(err, verify.ErrNotPDF):
		return webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodePDFDamaged, "The file is not a PDF, is damaged or has a password")
	case err != nil:
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Verify", report)
}
