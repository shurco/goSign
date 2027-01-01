package api

import (
	"cmp"
	"errors"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/export"
	"github.com/shurco/firmisto/internal/idempotency"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const exportNotFound = "Export not found"

// ExportHandler is /v1/exports: the whole archive of the organization in one file.
type ExportHandler struct {
	service *export.Service
	exports *queries.ExportQueries
}

// NewExportHandler creates the handler.
func NewExportHandler(service *export.Service, exports *queries.ExportQueries) *ExportHandler {
	return &ExportHandler{service: service, exports: exports}
}

// RegisterRoutes registers the routes of exports. once is idempotency.Handler, for the route that creates.
func (h *ExportHandler) RegisterRoutes(router fiber.Router, once fiber.Handler) {
	manage := authz.Require(authz.ExportManage)
	router.Get("/", manage, h.List)
	router.Post("/", manage, once, h.Create)
	router.Get("/:id", manage, h.Get)
	router.Delete("/:id", manage, h.Delete)
}

// exportAnswer is an export as the owner and the administrators see it.
type exportAnswer struct {
	ID     string   `json:"id"`
	State  string   `json:"state"` // pending, running, ready, failed or expired
	From   string   `json:"from"`  // days of creation of the documents, empty without a limit
	To     string   `json:"to"`
	States []string `json:"states"`
	Done   int      `json:"done"` // documents in the archive so far
	Total  int      `json:"total"`
	FileID string   `json:"file_id"` // for GET /v1/files/{id}, empty unless ready
	Size   int64    `json:"size"`    // bytes of the archive, 0 unless ready
	// URL downloads the archive without a sign-in for one minute. Only GET /v1/exports/{id} gives it.
	URL        string     `json:"url,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at"`
	Error      string     `json:"error"` // of a failed one: storage, file_damaged or failed
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

func newExportAnswer(e queries.Export) exportAnswer {
	answer := exportAnswer{
		ID: e.ID, State: e.State, From: e.Filter.From, To: e.Filter.To, States: e.Filter.States, Done: e.Done, Total: e.Total,
		FileID: e.FileID, ExpiresAt: e.ExpiresAt, Error: e.Error, CreatedAt: e.CreatedAt, FinishedAt: e.FinishedAt,
	}
	if e.FileID != "" {
		answer.Size = e.Size
	}
	return answer
}

// Create asks for an export
// @Summary Export the archive
// @Description Starts to build one ZIP file with the documents of the chosen states, created between from and to (both days included, in the time zone of the organization), and with all templates. The worker builds it and emails the user who has asked; an API key gets no email and asks GET /v1/exports/{id}. One export of an organization is built at a time, and at most three are kept ready: delete one, or wait until it expires.
// @Tags Exports
// @Accept json
// @Produce json
// @Param Idempotency-Key header string false "Repeating the request with the same key and body returns the first answer"
// @Param body body queries.ExportFilter true "states: completed, sent, declined, expired, voided, draft"
// @Success 201 {object} exportAnswer
// @Failure 409 {object} map[string]any "export_in_progress: another export is not finished; export_limit: three exports are ready; idempotency_in_progress"
// @Failure 422 {object} map[string]any "fields_invalid; idempotency_key_reused"
// @Router /v1/exports [post]
func (h *ExportHandler) Create(c fiber.Ctx) error {
	var request queries.ExportFilter
	if err := c.Bind().Body(&request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	filter, problems := export.Check(request)
	if len(problems) > 0 {
		return webutil.NewErrorData(fiber.StatusUnprocessableEntity, webutil.CodeFieldsInvalid,
			"The export cannot be started", map[string]any{"fields": problems})
	}

	p := authz.From(c)
	id := cmp.Or(idempotency.ResourceID(c), uuid.New().String())
	// A repeated request after a crash finds the export that it has made.
	made, err := h.exports.Get(c.Context(), p.OrgID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		made, err = h.service.Request(c.Context(), p.OrgID, id, p.UserID, filter)
	}
	if errors.Is(err, queries.ErrExportRunning) {
		return webutil.NewError(fiber.StatusConflict, webutil.CodeExportInProgress, "An export of the organization is not finished yet")
	}
	if errors.Is(err, export.ErrLimit) {
		return webutil.NewError(fiber.StatusConflict, webutil.CodeExportLimit, "Delete a ready export first, or wait until one expires")
	}
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusCreated, "export", newExportAnswer(made))
}

// List returns the exports
// @Summary List exports
// @Description Returns the exports of the organization, the newest first.
// @Tags Exports
// @Produce json
// @Param limit query int false "Number of exports, at most 100" default(100)
// @Param cursor query string false "next_cursor of the answer before"
// @Success 200 {object} object{items=[]exportAnswer,next_cursor=string}
// @Failure 400 {object} map[string]any
// @Router /v1/exports [get]
func (h *ExportHandler) List(c fiber.Ctx) error {
	exports, err := h.exports.List(c.Context(), authz.From(c).OrgID)
	if err != nil {
		return err
	}
	answers := make([]exportAnswer, len(exports))
	for i, e := range exports {
		answers[i] = newExportAnswer(e)
	}
	page, err := pageOf(c, answers, func(e exportAnswer) string { return newestFirst(e.CreatedAt, e.ID) })
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "exports", page)
}

// Get returns an export
// @Summary Get an export
// @Description Returns the state of an export and how many documents are in it. A ready one has file_id for GET /v1/files/{id} until expires_at, seven days after it was made, and url, which a browser can follow without a sign-in for one minute.
// @Tags Exports
// @Produce json
// @Param id path string true "Export ID"
// @Success 200 {object} exportAnswer
// @Failure 404 {object} map[string]any
// @Router /v1/exports/{id} [get]
func (h *ExportHandler) Get(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	e, err := h.exports.Get(c.Context(), authz.From(c).OrgID, id)
	if err != nil {
		return queryFailure(c, err, exportNotFound, "Failed to get the export")
	}
	answer := newExportAnswer(e)
	answer.URL = h.service.URL(e)
	return webutil.Response(c, fiber.StatusOK, "export", answer)
}

// Delete removes an export
// @Summary Delete an export
// @Description Removes the export and its file at once. A build that runs stops. The documents stay.
// @Tags Exports
// @Produce json
// @Param id path string true "Export ID"
// @Success 200 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/exports/{id} [delete]
func (h *ExportHandler) Delete(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	if err := h.service.Delete(c.Context(), authz.From(c).OrgID, id); err != nil {
		return queryFailure(c, err, exportNotFound, "Failed to delete the export")
	}
	return webutil.Response(c, fiber.StatusOK, "Export deleted", nil)
}
