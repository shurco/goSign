package api

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// FileHandler serves the pictures of pages, the files that signers have attached and the archives of exports.
// Files of other kinds have the routes of their documents, so the address of a picture reveals no second id.
type FileHandler struct {
	store   *files.Store
	queries *queries.FileQueries
	exports *queries.ExportQueries
}

// NewFileHandler creates a handler of pictures.
func NewFileHandler(store *files.Store, fileQueries *queries.FileQueries, exports *queries.ExportQueries) *FileHandler {
	return &FileHandler{store: store, queries: fileQueries, exports: exports}
}

// RegisterRoutes adds the route of a signed-in sender.
func (h *FileHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/:id", authz.Require(authz.TemplateRead), h.Get)
}

// Signed answers an address with a signature, which needs no sign-in: the signature alone decides, and for
// the archive of an export also its state. It passes a request without one on to the route of
// RegisterRoutes, so it comes before that.
func (h *FileHandler) Signed(c fiber.Ctx) error {
	if !c.Request().URI().QueryArgs().Has("sig") {
		return c.Next()
	}
	id, variant := c.Params("id"), c.Query("variant")
	left, ok := h.store.Signed(id, variant, c.Query("exp"), c.Query("sig"))
	if ok && variant == "" {
		return h.signedArchive(c, id)
	}
	if !ok || !isPicture(variant) {
		return fiber.ErrNotFound
	}
	f, err := h.queries.PublicPicture(c.Context(), id, variant)
	return h.picture(c, f, err, "private, max-age="+strconv.Itoa(int(left.Seconds())))
}

// Get returns a picture of a page of the organization, or an attached file
// @Summary Get a picture of a page, an attached file or the archive of an export
// @Description With variant: the preview or the thumbnail of a page. An address with exp and sig, which the API gives out, needs no sign-in. Without variant, as a download: a file that a signer has signed with, or the ZIP archive of a ready export, which only an owner, an administrator or a key with the role admin gets. The url of GET /v1/exports/{id} is such an address of an archive; it holds for one minute.
// @Tags Files
// @Produce png
// @Param id path string true "Page ID, file ID of an attachment, or file_id of an export"
// @Param variant query string false "preview or thumb, none for an attachment and an export"
// @Param exp query string false "Of a signed address"
// @Param sig query string false "Of a signed address"
// @Success 200 {file} binary
// @Failure 403 {object} map[string]any "forbidden: the archive of an export, without the right to it"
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
	if errors.Is(err, pgx.ErrNoRows) {
		return h.archive(c, id)
	}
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

// archive answers with the ZIP file of an export to one who has signed in.
func (h *FileHandler) archive(c fiber.Ctx, id string) error {
	p := authz.From(c)
	f, asked, err := h.exports.Download(c.Context(), p.OrgID, id)
	if err != nil {
		return queryFailure(c, err, "File not found", "Failed to read the file")
	}
	if !p.Can(authz.ExportManage) {
		return fiber.ErrForbidden
	}
	return h.stream(c, f, asked)
}

// signedArchive is archive for a signed address. The export has to be ready and young enough now, too.
func (h *FileHandler) signedArchive(c fiber.Ctx, id string) error {
	var f files.File
	var asked time.Time
	orgID, err := h.exports.Owner(c.Context(), id)
	if err == nil {
		f, asked, err = h.exports.Download(c.Context(), orgID, id)
	}
	if err != nil {
		return queryFailure(c, err, "File not found", "Failed to read the file")
	}
	return h.stream(c, f, asked)
}

// stream sends an archive as it is read: it can have gigabytes.
func (h *FileHandler) stream(c fiber.Ctx, f files.File, asked time.Time) error {
	// The file is read after the handler has returned.
	r, err := h.store.Reader(context.WithoutCancel(c.Context()), f)
	if err != nil {
		return queryFailure(c, err, "File not found", "Failed to read the file")
	}
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return files.Download(c, r, f, "firmisto-export-"+asked.UTC().Format(time.DateOnly)+".zip")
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
