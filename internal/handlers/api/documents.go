package api

import (
	"encoding/hex"
	"slices"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/pdfimport"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// DocumentHandler is /v1/documents. This file and document_list.go read, document_actions.go changes.
type DocumentHandler struct {
	service   *signing.Service
	documents *queries.DocumentQueries
	files     *files.Store
	importer  *pdfimport.Importer // of documents from files
}

// NewDocumentHandler creates the handler.
func NewDocumentHandler(service *signing.Service, documents *queries.DocumentQueries, files *files.Store, importer *pdfimport.Importer) *DocumentHandler {
	return &DocumentHandler{service: service, documents: documents, files: files, importer: importer}
}

// RegisterRoutes registers the routes of documents. once is idempotency.Handler, for the route that creates.
func (h *DocumentHandler) RegisterRoutes(router fiber.Router, once fiber.Handler) {
	read, write := authz.Require(authz.DocumentRead), authz.Require(authz.DocumentWrite)
	router.Get("/", read, h.List)
	router.Post("/", write, once, h.Create)
	router.Get("/:id", read, h.Get)
	router.Patch("/:id", write, h.Update)
	router.Post("/:id/send", write, h.Send)
	router.Post("/:id/void", write, h.Void)
	router.Post("/:id/remind", write, h.Remind)
	router.Post("/:id/seal", write, h.Seal)
	router.Get("/:id/file", read, h.File)
	router.Get("/:id/events", read, h.Events)
	router.Get("/:id/signers", read, h.Signers)
	router.Patch("/:id/signers/:signer_id", write, h.UpdateSigner)
	router.Post("/:id/signers/:signer_id/link", write, h.Link) // who has the link can sign
}

// documentAnswer is a document as members see it: what the list has too, and its form.
type documentAnswer struct {
	queries.DocumentFields
	Form     *docform.Form  `json:"form"`     // null for a draft with a template: it is copied when the draft is sent, or at once with values
	Timezone string         `json:"timezone"` // of the form that was sent, empty for most drafts
	Signers  []signerAnswer `json:"signers"`
	// Warnings and Import are about the files of a new document: links_removed, fonts_not_embedded,
	// fields_not_imported, tags_covered, and what the files have given besides their pages.
	Warnings []string          `json:"warnings,omitzero"`
	Import   pdfimport.Summary `json:"import,omitzero"`
}

// signerAnswer is a signer as members see them. The link is only in the answer to the creation: asking for
// it leaves a trace.
type signerAnswer struct {
	queries.SignerFields
	// Method and Files are what a signer has signed with. Only GET /v1/documents/:id has them.
	Method string                 `json:"method,omitzero"` // drawn, typed or upload, if the signing page has said it
	Files  []signing.AttachedFile `json:"files,omitzero"`
	// SigningURL is only in the answer to the creation, for the delivery link.
	SigningURL string `json:"signing_url,omitzero"`
}

func newDocumentAnswer(d *signing.Document) documentAnswer {
	answer := documentAnswer{
		DocumentFields: queries.DocumentFields{
			ID: d.ID, Title: d.Title, Message: d.Message, Locale: d.Locale, Status: d.Status, Sealed: d.FileID != "",
			ExpiresAt: d.ExpiresAt, ReminderDays: d.ReminderDays, SentAt: d.SentAt, FinishedAt: d.FinishedAt,
			CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, ExternalID: d.ExternalID, Metadata: d.Metadata,
		},
		Form: d.Form, Signers: make([]signerAnswer, len(d.Signers)),
	}
	if d.TemplateID != "" {
		answer.TemplateID = &d.TemplateID
	}
	if d.Form != nil {
		answer.Timezone = d.Form.Timezone
	}
	for i, signer := range d.Signers {
		answer.Signers[i] = newSignerAnswer(signer)
	}
	return answer
}

func newSignerAnswer(s signing.Signer) signerAnswer {
	return signerAnswer{SignerFields: queries.SignerFields{
		ID: s.ID, RoleID: s.RoleID, Position: s.Position, Name: s.Name, Email: s.Email, Phone: s.Phone, Delivery: s.Delivery,
		State: s.Status, InvitedAt: s.InvitedAt, OpenedAt: s.OpenedAt, SignedAt: s.SignedAt, DeclinedAt: s.DeclinedAt,
		DeclineReason: s.DeclineReason, IP: s.IP, Location: s.Location,
	}}
}

// document reads the document in the path. A foreign one is a 404.
func (h *DocumentHandler) document(c fiber.Ctx) (*signing.Document, error) {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return nil, err
	}
	return h.service.Document(c.Context(), authz.From(c).OrgID, id)
}

// signer reads the signer in the path, who must belong to the document in the path.
func (h *DocumentHandler) signer(c fiber.Ctx) (signing.Signer, error) {
	id, err := webutil.UUIDParam(c, "signer_id")
	if err != nil {
		return signing.Signer{}, err
	}
	document, err := h.document(c)
	if err != nil {
		return signing.Signer{}, err
	}
	i := slices.IndexFunc(document.Signers, func(s signing.Signer) bool { return s.ID == id })
	if i < 0 {
		return signing.Signer{}, webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Signer not found")
	}
	return document.Signers[i], nil
}

// Get returns a document
// @Summary Get a document
// @Description Returns a document with its form and its signers, without links and answers. A signer who has signed has the way of the signature in method, and the attached files in files.
// @Tags Documents
// @Produce json
// @Param id path string true "Document ID"
// @Success 200 {object} documentAnswer
// @Failure 404 {object} map[string]any
// @Router /v1/documents/{id} [get]
func (h *DocumentHandler) Get(c fiber.Ctx) error {
	document, err := h.document(c)
	if err != nil {
		return err
	}
	signed, err := h.service.SignedWith(c.Context(), document)
	if err != nil {
		return err
	}
	answer := newDocumentAnswer(document)
	for i := range answer.Signers {
		with := signed[answer.Signers[i].ID]
		answer.Signers[i].Method, answer.Signers[i].Files = with.Method, with.Files
	}
	return webutil.Response(c, fiber.StatusOK, "document", answer)
}

// File returns the finished PDF
// @Summary Download the finished document
// @Description Returns the PDF with all answers and a page about the signatures. 409 file_not_ready until everybody has signed and the worker has made the file, seal_failed if the worker has given up.
// @Tags Documents
// @Produce application/pdf
// @Param id path string true "Document ID"
// @Success 200 {file} file
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/documents/{id}/file [get]
func (h *DocumentHandler) File(c fiber.Ctx) error {
	document, err := h.document(c)
	if err != nil {
		return err
	}
	return document.Finished().Serve(c, h.files)
}

// Events returns the journal
// @Summary Get the journal of a document
// @Description Returns what has happened to the document, the oldest first. chain is about the whole journal and tells whether the journal, the form, the answers, the finished PDF and the states still fit together: ok, events, head (the last hash), and broken_at with a reason if they do not. next_cursor is empty at the end of the list.
// @Tags Documents
// @Produce json
// @Param id path string true "Document ID"
// @Param limit query int false "Number of events, at most 100" default(100)
// @Param cursor query string false "next_cursor of the answer before"
// @Success 200 {object} object{items=[]queries.JournalEvent,next_cursor=string,chain=object{ok=bool,events=int,head=string,broken_at=int,reason=string}}
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/documents/{id}/events [get]
func (h *DocumentHandler) Events(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	orgID := authz.From(c).OrgID
	chain, err := h.service.VerifyChain(c.Context(), orgID, id) // 404 for a foreign document
	if err != nil {
		return err
	}
	events, err := h.documents.Journal(c.Context(), orgID, id)
	if err != nil {
		return err
	}
	list, err := pageOf(c, events, func(e queries.JournalEvent) string { return ordinal(e.Seq, "") })
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "events", map[string]any{
		"items": list.Items, "next_cursor": list.NextCursor,
		"chain": map[string]any{
			"ok": chain.OK, "events": chain.Events, "head": hex.EncodeToString(chain.Head), "broken_at": chain.BrokenAt, "reason": chain.Reason,
		},
	})
}

// Signers returns the signers
// @Summary List the signers of a document
// @Description Returns the signers in the order of signing. next_cursor is empty at the end of the list.
// @Tags Documents
// @Produce json
// @Param id path string true "Document ID"
// @Param limit query int false "Number of signers, at most 100" default(100)
// @Param cursor query string false "next_cursor of the answer before"
// @Success 200 {object} webutil.List[signerAnswer]
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/documents/{id}/signers [get]
func (h *DocumentHandler) Signers(c fiber.Ctx) error {
	document, err := h.document(c)
	if err != nil {
		return err
	}
	// The order of the signers of a document: by position, then by role.
	list, err := pageOf(c, newDocumentAnswer(document).Signers, func(s signerAnswer) string { return ordinal(s.Position, s.RoleID) })
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "signers", list)
}
