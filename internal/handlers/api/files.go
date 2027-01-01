package api

import (
	"strconv"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// FileHandler serves the pictures of pages and the files that signers have attached. Files of other kinds
// have the routes of their documents, so the address of a picture reveals no second id.
type FileHandler struct {
	store   *files.Store
	queries *queries.FileQueries
}

// NewFileHandler creates a handler of pictures.
func NewFileHandler(store *files.Store, fileQueries *queries.FileQueries) *FileHandler {
	return &FileHandler{store: store, queries: fileQueries}
}

// RegisterRoutes adds the route of a signed-in sender.
func (h *FileHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/:id", authz.Require(authz.TemplateRead), h.Get)
}

// Signed answers an address with a signature, which needs no sign-in: the signature alone decides.
// It passes a request without one on to the route of RegisterRoutes, so it comes before that.
func (h *FileHandler) Signed(c fiber.Ctx) error {
	if !c.Request().URI().QueryArgs().Has("sig") {
		return c.Next()
	}
	id, variant := c.Params("id"), c.Query("variant")
	left, ok := h.store.Signed(id, variant, c.Query("exp"), c.Query("sig"))
	if !ok || !isPicture(variant) {
		return fiber.ErrNotFound
	}
	f, err := h.queries.PublicPicture(c.Context(), id, variant)
	return h.picture(c, f, err, "private, max-age="+strconv.Itoa(int(left.Seconds())))
}

// Get returns a picture of a page of the organization, or an attached file
// @Summary Get a picture of a page or an attached file
// @Description With variant: the preview or the thumbnail of a page. An address with exp and sig, which the API gives out, needs no sign-in. Without variant: a file that a signer has signed with, as a download.
// @Tags Files
// @Produce png
// @Param id path string true "Page ID, or file ID of an attachment"
// @Param variant query string false "preview or thumb, none for an attachment"
// @Success 200 {file} binary
// @Failure 404 {object} map[string]any
// @Router /v1/files/{id} [get]
func (h *FileHandler) Get(c fiber.Ctx) error {
	variant := c.Query("variant")
	if variant == "" {
		return h.attachment(c)
	}
	if !isPicture(variant) {
		return fiber.ErrNotFound
	}
	f, err := h.queries.Child(c.Context(), authz.From(c).OrgID, c.Params("id"), variant)
	return h.picture(c, f, err, "private, no-cache")
}

// attachment answers with a file of a signer. It is a part of a document, not of a template.
func (h *FileHandler) attachment(c fiber.Ctx) error {
	if !authz.From(c).Can(authz.DocumentRead) {
		return fiber.ErrForbidden
	}
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	f, err := h.queries.SignedAttachment(c.Context(), authz.From(c).OrgID, id)
	var data []byte
	if err == nil {
		data, f, err = h.store.Open(c.Context(), f.OrgID, f.ID)
	}
	if err != nil {
		return queryFailure(c, err, "File not found", "Failed to read the file")
	}
	c.Set(fiber.HeaderCacheControl, "private, no-cache")
	return files.Serve(c, data, f, f.Name)
}

func isPicture(variant string) bool {
	return variant == files.KindPreview || variant == files.KindThumb
}

// picture answers with the file that a query has found.
func (h *FileHandler) picture(c fiber.Ctx, f files.File, err error, cache string) error {
	var data []byte
	if err == nil {
		data, f, err = h.store.Open(c.Context(), f.OrgID, f.ID)
	}
	if err != nil {
		return queryFailure(c, err, "File not found", "Failed to read the file")
	}
	c.Set(fiber.HeaderCacheControl, cache)
	return files.Serve(c, data, f, "")
}
