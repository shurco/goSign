package api

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/batch"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	maxBatchMessage   = 5000 // characters: every document of the batch keeps a copy
	maxBatchLocale    = 10
	maxBatchReminders = 100 // signing allows 10 different days, but sorts the list again for every row
)

var rowStates = []string{
	queries.RowNew, queries.RowReady, queries.RowInvalid, queries.RowSent, queries.RowFailed, queries.RowCancelled,
}

type batchRowAnswer struct {
	Row        int                `json:"row"` // as a spreadsheet counts: the header is row 1
	State      string             `json:"state"`
	Data       []string           `json:"data"` // the cells
	Errors     []queries.RowError `json:"errors"`
	DocumentID string             `json:"document_id,omitzero"` // once it is sent
}

type batchMappingRequest struct {
	Mapping map[string]int       `json:"mapping" validate:"required"`
	Options queries.BatchOptions `json:"options"`
}

// SaveMapping chooses the columns and checks the rows
// @Summary Choose the columns and check the rows
// @Description Every signer of the template needs a column for the name and one for the email address. Each row is checked as its document would be, and gets the state ready or invalid with its errors. No document is made. Can be repeated until the start. Without options.expires_at and options.reminder_days each document gets those of the organization, and reminder_days [] is no reminders.
// @Tags Batches
// @Accept json
// @Produce json
// @Param id path string true "Bulk send ID"
// @Param body body batchMappingRequest true "Columns and what all documents share"
// @Success 200 {object} batchDetail
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any "batch_state or batch_erased"
// @Failure 422 {object} map[string]any "fields_invalid"
// @Router /v1/batches/{id}/mapping [put]
func (h *BatchHandler) SaveMapping(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	if err := checkFormBody(c); err != nil {
		return err
	}
	var request batchMappingRequest
	if err := webutil.BindJSON(c, &request); err != nil {
		return err
	}
	options := request.Options
	if len(options.ReminderDays) > maxBatchReminders {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("reminder_days has at most %d entries", maxBatchReminders))
	}
	if utf8.RuneCountInString(options.Message) > maxBatchMessage || utf8.RuneCountInString(options.Locale) > maxBatchLocale {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("The message is at most %d characters, the locale %d", maxBatchMessage, maxBatchLocale))
	}
	b, err := h.service.SaveMapping(c.Context(), authz.From(c).OrgID, id, request.Mapping, options)
	if err != nil {
		return err
	}
	return h.detail(c, fiber.StatusOK, b)
}

// Rows returns the rows of a bulk send
// @Summary List the rows of a bulk send
// @Description Returns the rows in the order of the file, with their errors. next_cursor is empty at the end of the list.
// @Tags Batches
// @Produce json
// @Param id path string true "Bulk send ID"
// @Param state query string false "new, ready, invalid, sent, failed or cancelled"
// @Param limit query int false "Number of rows, at most 100" default(100)
// @Param cursor query string false "next_cursor of the answer before"
// @Success 200 {object} webutil.List[batchRowAnswer]
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/batches/{id}/rows [get]
func (h *BatchHandler) Rows(c fiber.Ctx) error {
	b, err := h.batch(c)
	if err != nil {
		return err
	}
	state, err := rowState(c)
	if err != nil {
		return err
	}
	after := 0
	if cursor := c.Query("cursor"); cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err == nil {
			after, err = strconv.Atoi(string(raw))
		}
		if err != nil || after < 0 || after > 1<<30 {
			return errCursor
		}
	}
	limit := limitParam(c, 100)
	rows, err := h.batches.Rows(c.Context(), b.OrganizationID, b.ID, state, after, limit+1)
	if err != nil {
		return err
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		next = base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(rows[limit-1].No)))
	}
	items := make([]batchRowAnswer, len(rows))
	for i, row := range rows {
		items[i] = batchRowAnswer{Row: row.No, State: row.State, Data: row.Cells, Errors: row.Errors}
		if row.State == queries.RowSent {
			items[i].DocumentID = row.DocumentID
		}
	}
	return webutil.Response(c, fiber.StatusOK, "rows", webutil.NewList(items, next))
}

func rowState(c fiber.Ctx) (string, error) {
	state := c.Query("state")
	if state != "" && !slices.Contains(rowStates, state) {
		return "", fiber.NewError(fiber.StatusBadRequest, "The state is one of "+strings.Join(rowStates, ", "))
	}
	return state, nil
}

// Start sends a checked bulk send
// @Summary Start a bulk send
// @Description Sends one document for every ready row, in the background. The invalid rows are left out. Whoever starts it is the sender of the documents. An organization sends one bulk send at a time: a second one gets 409 batch_running with the id and file_name of the first in data.
// @Tags Batches
// @Produce json
// @Param id path string true "Bulk send ID"
// @Success 200 {object} batchDetail
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any "batch_state, batch_running or batch_erased"
// @Failure 422 {object} map[string]any "fields_invalid: no row can be sent"
// @Failure 503 {object} map[string]any "email_not_configured"
// @Router /v1/batches/{id}/start [post]
func (h *BatchHandler) Start(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	b, err := h.service.Start(c.Context(), authz.From(c), id, signing.MetaOf(c))
	if err != nil {
		return err
	}
	return h.detail(c, fiber.StatusOK, b)
}

// Cancel stops a bulk send
// @Summary Cancel a bulk send
// @Description The rows that are not sent yet are not sent any more. The documents that are sent stay, each can be voided. 30 days after a bulk send ends, and 30 days after the upload of one that was never started, the columns and the data and errors of its rows are erased.
// @Tags Batches
// @Produce json
// @Param id path string true "Bulk send ID"
// @Success 200 {object} batchDetail
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any "batch_state or batch_erased"
// @Router /v1/batches/{id}/cancel [post]
func (h *BatchHandler) Cancel(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	b, err := h.service.Cancel(c.Context(), authz.From(c).OrgID, id)
	if err != nil {
		return err
	}
	return h.detail(c, fiber.StatusOK, b)
}

// Result returns the rows as CSV
// @Summary Download the result of a bulk send
// @Description Returns the file with the row number, the state, the document ID and the errors of every row, with the delimiter of the uploaded file. A cell that a spreadsheet could take for a formula begins with an apostrophe, which the next upload takes off. With state=invalid these are the rows to correct.
// @Tags Batches
// @Produce text/csv
// @Param id path string true "Bulk send ID"
// @Param state query string false "new, ready, invalid, sent, failed or cancelled"
// @Success 200 {file} file
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/batches/{id}/result.csv [get]
func (h *BatchHandler) Result(c fiber.Ctx) error {
	b, err := h.batch(c)
	if err != nil {
		return err
	}
	state, err := rowState(c)
	if err != nil {
		return err
	}
	rows, err := h.batches.Rows(c.Context(), b.OrganizationID, b.ID, state, 0, batch.MaxRows)
	if err != nil {
		return err
	}
	c.Attachment("result.csv")
	c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.Send(batch.Result(b, rows))
}
