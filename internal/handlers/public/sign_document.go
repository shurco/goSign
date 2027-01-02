package handlers

import (
	"context"
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/sealing"
	"github.com/shurco/firmisto/internal/signing"
)

const (
	// documentPlaces is how many requests for a document the server takes at the same time. One of them makes the
	// file, the others wait and hold nothing of it.
	documentPlaces = 4
	// documentTimeLimit is for one document, with the wait for the files before it. nginx gives up after 120 seconds.
	documentTimeLimit = 100 * time.Second
)

// Document returns the pages with the values of the sender and without answers
// @Summary Download the document before signing
// @Description Returns the PDF of the pages in the order of the form, with the values of the read-only fields and without answers and signatures, named after the title. Only when GET /v1/sign/{token} has pages: in the turn of the signer.
// @Tags sign
// @Produce application/pdf
// @Param token path string true "Token of the link"
// @Success 200 {file} file
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Failure 429 {object} map[string]any "rate_limited: too many requests, another request with this token is still running, or the server is busy with other files"
// @Router /v1/sign/{token}/document [get]
func (h *SignHandler) Document(c fiber.Ctx) error {
	token := c.Params("token")
	if _, running := h.signers.LoadOrStore(token, nil); running {
		return busy(c)
	}
	defer h.signers.Delete(token)
	// Only a signer whose turn it is takes a place.
	if _, err := h.service.Unsigned(c.Context(), token); err != nil {
		return err
	}
	// The context of Fiber never ends, so the wait needs a limit of its own.
	ctx, cancel := context.WithTimeout(c.Context(), documentTimeLimit)
	defer cancel()
	done, ok := h.takeTurn(ctx)
	if !ok {
		return busy(c)
	}
	defer done()
	// The wait can be long: the document may be voided, or the link replaced, by now.
	document, err := h.service.Unsigned(c.Context(), token)
	if err != nil {
		return err
	}
	data, err := sealing.Document(ctx, h.files, h.engine, document.OrganizationID, document.Form, document.Values)
	if errors.Is(err, context.DeadlineExceeded) {
		return busy(c)
	}
	if err != nil {
		return err
	}
	return signing.ServePDF(c, data, document.Title)
}

// takeTurn waits until nobody else works on a large file. false if too many wait already, or if ctx ends first.
// The caller calls done when the file is made.
func (h *SignHandler) takeTurn(ctx context.Context) (done func(), ok bool) {
	select {
	case h.places <- struct{}{}:
	default:
		return nil, false
	}
	select {
	case h.turn <- struct{}{}:
		return func() { <-h.turn; <-h.places }, true
	case <-ctx.Done():
		<-h.places
		return nil, false
	}
}
