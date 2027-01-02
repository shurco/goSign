package api

import (
	"cmp"
	"errors"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/batch"
	"github.com/shurco/firmisto/internal/idempotency"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const maxFileName = 255 // characters

// BatchHandler is /v1/batches: one template sent to the people of a CSV file. This file uploads and
// reads a bulk send, batch_actions.go does the rest.
type BatchHandler struct {
	service *batch.Service
	batches *queries.BatchQueries
}

// NewBatchHandler creates the handler.
func NewBatchHandler(service *batch.Service, batches *queries.BatchQueries) *BatchHandler {
	return &BatchHandler{service: service, batches: batches}
}

// RegisterRoutes registers the routes of bulk sends. once is idempotency.Handler, for the route that creates.
// Reading needs the right to send too: a bulk send answers the cells of its file.
func (h *BatchHandler) RegisterRoutes(router fiber.Router, once fiber.Handler) {
	bulk := authz.Require(authz.BatchWrite)
	router.Get("/", bulk, h.List)
	router.Post("/", bulk, once, h.Create)
	router.Get("/:id", bulk, h.Get)
	router.Put("/:id/mapping", bulk, h.SaveMapping)
	router.Get("/:id/rows", bulk, h.Rows)
	router.Post("/:id/start", bulk, h.Start)
	router.Post("/:id/cancel", bulk, h.Cancel)
	router.Get("/:id/result.csv", bulk, h.Result)
}

// batchCounts are the rows by what has happened to them. Before the columns are chosen all are 0.
type batchCounts struct {
	Ready     int `json:"ready"` // checked, and not sent yet
	Invalid   int `json:"invalid"`
	Sent      int `json:"sent"`
	Failed    int `json:"failed"`
	Cancelled int `json:"cancelled"`
}

type batchAnswer struct {
	ID           string      `json:"id"`
	TemplateID   *string     `json:"template_id"` // null if the template is gone
	TemplateName string      `json:"template_name"`
	FileName     string      `json:"file_name"`
	State        string      `json:"state"` // draft, checked, running, done or cancelled
	Total        int         `json:"total"` // rows of the file
	Counts       batchCounts `json:"counts"`
	CreatedAt    time.Time   `json:"created_at"`
	DataErasedAt *time.Time  `json:"data_erased_at"` // when the columns and the data of the rows were erased, else null
}

type batchDetail struct {
	batchAnswer
	Columns []string             `json:"columns"` // the header of the file
	Sample  []string             `json:"sample"`  // the cells of its first row
	Targets []batch.Target       `json:"targets"` // what the columns can give
	Mapping map[string]int       `json:"mapping"` // target -> number of a column, from 0
	Options queries.BatchOptions `json:"options"`
}

func newBatchAnswer(b queries.Batch) batchAnswer {
	answer := batchAnswer{
		ID: b.ID, TemplateName: b.TemplateName, FileName: b.FileName, State: batch.State(b), Total: b.Total, CreatedAt: b.CreatedAt,
		DataErasedAt: b.ErasedAt,
		Counts: batchCounts{
			Ready: b.Counts[queries.RowReady], Invalid: b.Counts[queries.RowInvalid], Sent: b.Counts[queries.RowSent],
			Failed: b.Counts[queries.RowFailed], Cancelled: b.Counts[queries.RowCancelled],
		},
	}
	if b.TemplateID != "" {
		answer.TemplateID = &b.TemplateID
	}
	return answer
}

// detail adds the targets, which are those of the checked form, else of the template as it is now.
func (h *BatchHandler) detail(c fiber.Ctx, status int, b queries.Batch) error {
	answer := batchDetail{
		batchAnswer: newBatchAnswer(b), Columns: b.Columns, Sample: b.Sample, Targets: []batch.Target{},
		Mapping: b.Mapping, Options: b.Options,
	}
	switch {
	case b.Form != nil:
		answer.Targets = batch.Targets(*b.Form)
	case b.TemplateID != "":
		template, err := h.service.Template(c.Context(), b.OrganizationID, b.TemplateID)
		if fiberErr, ok := errors.AsType[*fiber.Error](err); ok && fiberErr.Code == fiber.StatusNotFound {
			break // archived since
		}
		if err != nil {
			return err
		}
		answer.Targets = batch.Targets(template.Content)
	}
	return webutil.Response(c, status, "batch", answer)
}

// batch reads the batch in the path. A foreign one is a 404.
func (h *BatchHandler) batch(c fiber.Ctx) (queries.Batch, error) {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return queries.Batch{}, err
	}
	return h.service.Batch(c.Context(), authz.From(c).OrgID, id)
}

// List returns a part of the bulk sends
// @Summary List bulk sends
// @Description Returns the bulk sends of the organization, the newest first. next_cursor is empty at the end of the list.
// @Tags Batches
// @Produce json
// @Param limit query int false "Number of bulk sends, at most 100" default(20)
// @Param cursor query string false "next_cursor of the answer before"
// @Success 200 {object} webutil.List[batchAnswer]
// @Failure 400 {object} map[string]any
// @Router /v1/batches [get]
func (h *BatchHandler) List(c fiber.Ctx) error {
	after, err := cursorParam(c)
	if err != nil {
		return err
	}
	batches, next, err := h.batches.Batches(c.Context(), authz.From(c).OrgID, after, limitParam(c, 20))
	if err != nil {
		return err
	}
	items := make([]batchAnswer, len(batches))
	for i, b := range batches {
		items[i] = newBatchAnswer(b)
	}
	return webutil.Response(c, fiber.StatusOK, "batches", webutil.NewList(items, next))
}

// Create takes the file of a bulk send
// @Summary Upload the file of a bulk send
// @Description Takes a CSV file with a header, at most 2 MB and 1000 rows, and a template. The delimiter is a comma, a semicolon or a tab. A file that is not UTF-8 gets 422 csv_encoding: send it again with encoding. Nothing is sent: choose the columns next.
// @Tags Batches
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "CSV file"
// @Param template_id formData string true "Template ID"
// @Param encoding formData string false "utf-8, windows-1251 or windows-1252" default(utf-8)
// @Param Idempotency-Key header string false "Makes a repeated request answer like the first one"
// @Success 201 {object} batchDetail
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any "idempotency_in_progress"
// @Failure 422 {object} map[string]any "csv_invalid, csv_encoding, fields_invalid or idempotency_key_reused"
// @Router /v1/batches [post]
func (h *BatchHandler) Create(c fiber.Ctx) error {
	p := authz.From(c)
	form, err := c.MultipartForm()
	if err != nil || len(form.File["file"]) != 1 {
		return fiber.NewError(fiber.StatusBadRequest, "Send the CSV file as the form field file")
	}
	id := cmp.Or(idempotency.ResourceID(c), uuid.NewV4().String())
	// A repeated request after a crash.
	if existing, err := h.batches.Batch(c.Context(), p.OrgID, id); err == nil {
		return h.detail(c, fiber.StatusCreated, existing)
	}
	// Only the fields of the form: they are what the Idempotency-Key compares.
	field := func(name string) string { return strings.Join(form.Value[name], "") }
	templateID, err := uuid.Parse(field("template_id"))
	if err != nil {
		return webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Template not found")
	}
	header := form.File["file"][0]
	if header.Size > batch.MaxSize {
		return batch.ErrTooLarge
	}
	data, err := readFormFile(header)
	if err != nil {
		return err
	}
	table, err := batch.Parse(data, field("encoding"))
	if err != nil {
		return err
	}
	name := strings.ReplaceAll(strings.ToValidUTF8(filepath.Base(header.Filename), ""), "\x00", "")
	if runes := []rune(name); len(runes) > maxFileName {
		name = string(runes[:maxFileName])
	}
	b, err := h.service.Create(c.Context(), p, id, templateID.String(), name, table)
	if err != nil {
		return err
	}
	return h.detail(c, fiber.StatusCreated, b)
}

// Get returns a bulk send
// @Summary Get a bulk send
// @Description Returns the state and the counts of the rows, the columns of the file with the first row, and the targets that the columns can be mapped to.
// @Tags Batches
// @Produce json
// @Param id path string true "Bulk send ID"
// @Success 200 {object} batchDetail
// @Failure 404 {object} map[string]any
// @Router /v1/batches/{id} [get]
func (h *BatchHandler) Get(c fiber.Ctx) error {
	b, err := h.batch(c)
	if err != nil {
		return err
	}
	return h.detail(c, fiber.StatusOK, b)
}
