package api

import (
	"slices"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// documentStatuses are the states that a list can be asked for.
var documentStatuses = []string{
	signing.DocumentDraft, signing.DocumentSent, signing.DocumentCompleted,
	signing.DocumentDeclined, signing.DocumentExpired, signing.DocumentVoided,
}

// listFilter reads which documents of the list a request asks for. A wrong value is refused: without its
// filter the list would have documents that the client did not ask for.
func listFilter(c fiber.Ctx) (queries.DocumentFilter, error) {
	filter := queries.DocumentFilter{
		Group: c.Query("group"), Search: c.Query("q"), Status: c.Query("status"), ExternalID: c.Query("external_id"),
		TemplateID: c.Query("template_id"), Limit: limitParam(c, 20),
	}
	refuse := func(message string) (queries.DocumentFilter, error) {
		return filter, fiber.NewError(fiber.StatusBadRequest, message)
	}
	if !queries.IsDocumentGroup(filter.Group) {
		return refuse("The group is mine, others, draft or archive")
	}
	if filter.Status != "" && !slices.Contains(documentStatuses, filter.Status) {
		return refuse("The status is draft, sent, completed, declined, expired or voided")
	}
	if filter.TemplateID != "" {
		id, err := uuid.Parse(filter.TemplateID)
		if err != nil {
			return refuse("The template_id is not a UUID")
		}
		filter.TemplateID = id.String()
	}
	if after := c.Query("created_after"); after != "" {
		at, err := time.Parse(time.RFC3339, after)
		if err != nil {
			return refuse("created_after is a time as 2027-01-31T15:04:05Z")
		}
		filter.CreatedAfter = &at
	}
	var err error
	filter.After, err = cursorParam(c)
	return filter, err
}

// List returns a part of the documents
// @Summary List documents
// @Description Returns the documents of the organization, the newest first, each with its last event and its signers. A document has the same fields as in GET /v1/documents/{id}, without form and timezone. The filters narrow each other. counts is about all documents of the organization and follows none of them. next_cursor is empty at the end of the list.
// @Tags Documents
// @Produce json
// @Param group query string false "mine: it is the turn of the user, by the confirmed email address. others: it is the turn of somebody else. draft. archive: completed, declined, expired or voided. All documents without it"
// @Param q query string false "Part of the title, or of the name or the email address of a signer"
// @Param status query string false "draft, sent, completed, declined, expired or voided"
// @Param external_id query string false "The whole external_id of a document"
// @Param template_id query string false "Documents made from this template"
// @Param created_after query string false "Documents made after this time, as 2027-01-31T15:04:05Z (RFC 3339)"
// @Param limit query int false "Number of documents, at most 100" default(20)
// @Param cursor query string false "next_cursor of the answer before"
// @Success 200 {object} object{items=[]queries.DocumentRow,counts=queries.DocumentCounts,next_cursor=string}
// @Failure 400 {object} map[string]any
// @Router /v1/documents [get]
func (h *DocumentHandler) List(c fiber.Ctx) error {
	filter, err := listFilter(c)
	if err != nil {
		return err
	}

	p := authz.From(c)
	items, next, err := h.documents.Documents(c.Context(), p.OrgID, p.UserID, filter)
	if err != nil {
		return err
	}
	counts, err := h.documents.CountDocuments(c.Context(), p.OrgID, p.UserID)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "documents", map[string]any{"items": items, "counts": counts, "next_cursor": next})
}
