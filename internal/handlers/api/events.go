package api

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// EventHandler handles event requests
type EventHandler struct {
	documents *queries.DocumentQueries
}

// NewEventHandler creates new event handler
func NewEventHandler(documents *queries.DocumentQueries) *EventHandler {
	return &EventHandler{documents: documents}
}

type EventItem struct {
	ID           string `json:"id"` // <document id>:<number in its journal>
	Type         string `json:"type"`
	Message      string `json:"message"`
	DocumentName string `json:"document_name,omitempty"`
	SignerName   string `json:"signer_name,omitempty"` // of an event of a signer
	CreatedAt    string `json:"created_at"`
	IP           string `json:"ip,omitempty"`
	Location     string `json:"location,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// feedTypes are the events of the feed with the names and texts that the dashboard knows. The rest
// is in the journal of the document.
var feedTypes = map[string]struct{ name, message string }{
	signing.EventDocumentCreated:   {"submission_created", "Signing created"},
	signing.EventDocumentSent:      {"submission_sent", "Signing sent"},
	signing.EventDocumentCompleted: {"submission_completed", "Signing completed"},
	signing.EventSignerOpened:      {"submitter_opened", "Signer opened the document"},
	signing.EventSignerSigned:      {"submitter_completed", "Signer completed the document"},
	signing.EventSignerDeclined:    {"submitter_declined", "Signer declined the document"},
}

// List returns a part of the events
// @Summary List events
// @Description Returns the events of all documents of the organization, the newest first. next_cursor is empty at the end of the list.
// @Tags events
// @Param limit query int false "Number of events, at most 100" default(10)
// @Param cursor query string false "next_cursor of the answer before"
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Router /v1/events [get]
func (h *EventHandler) List(c fiber.Ctx) error {
	after, err := cursorParam(c)
	if err != nil {
		return err
	}
	limit := limitParam(c, 10)
	events, next, err := h.documents.Feed(c.Context(), authz.From(c).OrgID, slices.Collect(maps.Keys(feedTypes)), after, limit)
	if err != nil {
		return err
	}

	items := make([]EventItem, len(events))
	for i, event := range events {
		kind := feedTypes[event.Type]
		items[i] = EventItem{
			ID: fmt.Sprintf("%s:%d", event.DocumentID, event.Seq), Type: kind.name, Message: kind.message, DocumentName: event.Title,
			SignerName: event.SignerName,
			CreatedAt:  event.At.Format(time.RFC3339), IP: event.IP, Location: event.Location, Reason: event.Reason,
		}
	}
	return webutil.Response(c, fiber.StatusOK, "Events retrieved", map[string]any{
		"items": items, "total": len(items), "limit": limit, "next_cursor": next,
	})
}

// cursorParam reads where a part of a list begins.
func cursorParam(c fiber.Ctx) (queries.Cursor, error) {
	cursor, err := queries.ParseCursor(c.Query("cursor"))
	if err != nil {
		return cursor, fiber.NewError(fiber.StatusBadRequest, "The cursor is not valid")
	}
	return cursor, nil
}

// limitParam reads how long a part of a list may be, 100 at most.
func limitParam(c fiber.Ctx, usual int) int {
	limit := fiber.Query[int](c, "limit")
	if limit < 1 {
		return usual
	}
	return min(limit, 100)
}

// RegisterRoutes registers event routes
func (h *EventHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/", authz.Require(authz.DocumentRead), h.List)
}
