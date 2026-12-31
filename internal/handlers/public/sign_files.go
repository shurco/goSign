package handlers

import (
	"io"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

var errFileTooLarge = fiber.NewError(fiber.StatusRequestEntityTooLarge, "The file is larger than 10 MB")

// Attach keeps a file for a field of the type "file"
// @Summary Attach a file
// @Description For a field of the type "file" of the signer, in their turn. The content has to be a PDF, a JPEG or a PNG, at most 10 MB. A signer has one file per field, and a form asks a signer for at most 5: the next file of the field takes the place of this one. The answer of the field in /draft and /complete is data.
// @Tags sign
// @Accept multipart/form-data
// @Produce json
// @Param token path string true "Token of the link"
// @Param field_id formData string true "id of the field"
// @Param file formData file true "PDF, JPEG or PNG"
// @Success 200 {object} signing.AttachedFile
// @Failure 400 {object} map[string]any "there is no file"
// @Failure 404 {object} map[string]any "unknown link, or the signer has no such field"
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Failure 413 {object} map[string]any "The file is larger than 10 MB"
// @Failure 422 {object} map[string]any "fields_invalid: the content is not accepted"
// @Router /v1/sign/{token}/files [post]
func (h *SignHandler) Attach(c fiber.Ctx) error {
	// Nothing of the request is read for an unknown token.
	if _, err := h.view(c); err != nil {
		return err
	}
	// FormFile unpacks a compressed form to any size. No browser compresses an upload.
	if len(c.Request().Header.ContentEncoding()) > 0 {
		return fiber.ErrUnsupportedMediaType
	}
	header, err := c.FormFile("file")
	if err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "file is required", nil)
	}
	if header.Size > signing.MaxAttachment {
		return errFileTooLarge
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
	stored, err := h.service.Attach(c.Context(), c.Params("token"), c.FormValue("field_id"), header.Filename, data)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "attached", signing.Attached(stored))
}
