package handlers

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/sealing"
	"github.com/shurco/gosign/pkg/netguard"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/pdf/verify"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// revocationTimeout is for one request to an authority. Its address is in the certificate of the file.
const revocationTimeout = 10 * time.Second

// VerifyHandler checks the signatures of files that visitors send, and tells them about documents.
type VerifyHandler struct {
	documents *queries.DocumentQueries
	trust     *queries.TrustQueries
	keys      *sealing.Keys
	engine    *engine.Engine
}

// NewVerifyHandler creates a handler of the verification.
func NewVerifyHandler(documents *queries.DocumentQueries, trust *queries.TrustQueries, keys *sealing.Keys, e *engine.Engine) *VerifyHandler {
	return &VerifyHandler{documents: documents, trust: trust, keys: keys, engine: e}
}

// verifiedPDF is the answer about a file that somebody has sent.
type verifiedPDF struct {
	*verify.Report
	Document *queries.VerifiedDocument `json:"document"` // null if the file is not one of ours
}

// PDF checks a file
// @Summary Check the signatures of a PDF
// @Description Tells whether the file is unchanged since it was signed, and who signed it. If it is the
// @Description finished file of a document of this server, document says which. The file is not stored.
// @Tags verify
// @Accept multipart/form-data
// @Produce json
// @Param document formData file true "PDF, at most 50 MB"
// @Success 200 {object} verifiedPDF
// @Failure 400 {object} map[string]any "there is no file"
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

	report, err := h.check(c.Context(), data)
	switch {
	case errors.Is(err, verify.ErrTooLarge):
		return webutil.NewError(fiber.StatusRequestEntityTooLarge, webutil.CodePDFTooLarge, "The file is too large or too complex to check")
	case errors.Is(err, verify.ErrNotPDF):
		return webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodePDFDamaged, "The file is not a PDF, is damaged or has a password")
	case err != nil:
		return err
	}

	answer := verifiedPDF{Report: report}
	hash := sha256.Sum256(data)
	switch document, err := h.documents.BySHA256(c.Context(), hash[:]); {
	case err == nil:
		answer.Document = &document
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Verify", answer)
}

// check verifies the file against the trust lists and the keys of this server.
func (h *VerifyHandler) check(ctx context.Context, data []byte) (*verify.Report, error) {
	roots, err := h.trust.Roots(ctx)
	if err != nil {
		return nil, err
	}
	var ownErr error // the function of the options has no way to return one
	report, err := verify.Document(ctx, data, verify.Options{
		Roots: roots, HTTP: netguard.Client(netguard.Public, revocationTimeout), Now: time.Now(), Engine: h.engine,
		Own: func(fingerprint string) bool {
			ours, err := h.keys.IssuedHere(ctx, fingerprint)
			ownErr = cmp.Or(ownErr, err)
			return ours
		},
	})
	if ownErr != nil {
		return nil, ownErr
	}
	return report, err
}

// Document tells the state of a document of this server, for the QR code on its paper
// @Summary State of a document
// @Description State, time of completion, hash of the finished file and fingerprint of its certificate. No names.
// @Tags verify
// @Produce json
// @Param id path string true "id of the document"
// @Success 200 {object} queries.VerifiedDocument
// @Failure 404 {object} map[string]any "there is no such document, or it is a draft"
// @Router /v1/verify/documents/{id} [get]
func (h *VerifyHandler) Document(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	document, err := h.documents.FinishedFile(c.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		return webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Document not found")
	}
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Document", document)
}
