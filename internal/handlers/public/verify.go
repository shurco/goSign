package handlers

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/sealing"
	"github.com/shurco/gosign/pkg/netguard"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/pdf/verify"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

const (
	// revocationTimeout is for one request to an authority. Its address is in the certificate of the file.
	revocationTimeout = 10 * time.Second
	// verifyPlaces is how many files the server takes at the same time. Nobody has to sign in to send one. Only
	// the one whose turn it is comes into memory whole, the others wait on the disk or are small.
	verifyPlaces = 4
	// verifyTimeLimit is for one file, with the wait for the checks before it. nginx gives up after 120 seconds.
	verifyTimeLimit = 100 * time.Second
)

// VerifyHandler checks the signatures of files that visitors send, and tells them about documents.
type VerifyHandler struct {
	documents *queries.DocumentQueries
	trust     *queries.TrustQueries
	keys      *sealing.Keys
	engine    *engine.Engine
	places    chan struct{} // taken by the files that are here
	turn      chan struct{} // taken by the one that is in memory, or by an import
	timeLimit time.Duration

	clients   map[string]struct{} // the networks that have a file here
	clientsMu sync.Mutex
}

// NewVerifyHandler creates a handler of the verification. turn has room for one: whoever has it may have a large
// file in memory.
func NewVerifyHandler(documents *queries.DocumentQueries, trust *queries.TrustQueries, keys *sealing.Keys, e *engine.Engine, turn chan struct{}) *VerifyHandler {
	return &VerifyHandler{
		documents: documents, trust: trust, keys: keys, engine: e,
		places: make(chan struct{}, verifyPlaces), turn: turn, timeLimit: verifyTimeLimit,
		clients: map[string]struct{}{},
	}
}

// enter lets a client have one file here, so that nobody takes all places. false if it has one.
func (h *VerifyHandler) enter(client string) (leave func(), ok bool) {
	h.clientsMu.Lock()
	defer h.clientsMu.Unlock()
	if _, isHere := h.clients[client]; isHere {
		return nil, false
	}
	h.clients[client] = struct{}{}
	return func() {
		h.clientsMu.Lock()
		defer h.clientsMu.Unlock()
		delete(h.clients, client)
	}, true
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
// @Failure 429 {object} map[string]any "rate_limited: too many requests, or the server is busy with another file of this client or with those of others"
// @Router /v1/verify/pdf [post]
func (h *VerifyHandler) PDF(c fiber.Ctx) error {
	header, err := c.FormFile("document")
	if err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "document is required", nil)
	}
	if header.Size > engine.Defaults.MaxBytes {
		return tooLarge()
	}
	leave, ok := h.enter(middleware.ClientNetwork(c))
	if !ok {
		return busy(c)
	}
	defer leave()
	select {
	case h.places <- struct{}{}:
		defer func() { <-h.places }()
	default:
		return busy(c)
	}
	// The context of Fiber never ends, so the wait needs a limit of its own.
	ctx, cancel := context.WithTimeout(c.Context(), h.timeLimit)
	defer cancel()
	select {
	case h.turn <- struct{}{}:
		defer func() { <-h.turn }()
	case <-ctx.Done():
		return busy(c)
	}
	file, err := header.Open()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	data := make([]byte, header.Size) // io.ReadAll would take twice as much
	if _, err := io.ReadFull(file, data); err != nil {
		return err
	}
	report, err := h.check(ctx, data)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return busy(c)
	case errors.Is(err, verify.ErrTooLarge):
		return tooLarge()
	case errors.Is(err, verify.ErrNotPDF):
		return webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodePDFDamaged, "The file is not a PDF, is damaged or has a password")
	case err != nil:
		return err
	}

	answer := verifiedPDF{Report: report}
	hash := sha256.Sum256(data)
	switch document, err := h.documents.BySHA256(ctx, hash[:]); {
	case err == nil:
		answer.Document = &document
		// The hash proves where the seal is from, also if the key was a loaded one.
		for i := range report.Signatures {
			signature := &report.Signatures[i]
			signature.IssuedHere = signature.IssuedHere || signature.Fingerprint == document.Fingerprint
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Verify", answer)
}

func tooLarge() error {
	return webutil.NewError(fiber.StatusRequestEntityTooLarge, webutil.CodePDFTooLarge, "The file is too large or too complex to check")
}

// busy is an answer like the one of the limit of requests, so that clients know it.
func busy(c fiber.Ctx) error {
	c.Set(fiber.HeaderRetryAfter, "60")
	return webutil.NewError(fiber.StatusTooManyRequests, webutil.CodeRateLimited, "The server is busy with other files. Try again in a minute")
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
