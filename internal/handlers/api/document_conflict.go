package api

import (
	"errors"
	"slices"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// refusedByState answers a send or a void that was refused. If the state of the document is the reason,
// because it was sent, withdrawn or finished before, the answer is 409 with the code of the reason and
// the state in data.status. A client that repeats a request learns from it where the document is.
func (h *DocumentHandler) refusedByState(c fiber.Ctx, id string, err error, possible ...string) error {
	refusal, ok := errors.AsType[*fiber.Error](err)
	if !ok || (refusal.Code != fiber.StatusConflict && refusal.Code != fiber.StatusGone) {
		return err
	}
	document, readErr := h.service.Document(c.Context(), authz.From(c).OrgID, id)
	if readErr != nil {
		return readErr
	}
	if slices.Contains(possible, document.Status) {
		return err
	}
	return webutil.Conflict(err, map[string]any{"status": document.Status})
}
