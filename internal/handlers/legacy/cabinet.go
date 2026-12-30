// Package legacy answers the old pages of the web app on their old addresses. It only translates:
// internal/signing has the rules, internal/queries the reads. Plan 2C deletes it with the pages.
package legacy

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// SigningLinkHandler is /v1/signing-links.
type SigningLinkHandler struct {
	service   *signing.Service
	documents *queries.DocumentQueries
	files     *services.CompletedDocumentBuilder
}

// NewSigningLinkHandler creates the handler.
func NewSigningLinkHandler(service *signing.Service, documents *queries.DocumentQueries, files *services.CompletedDocumentBuilder) *SigningLinkHandler {
	return &SigningLinkHandler{service: service, documents: documents, files: files}
}

type createRequest struct {
	TemplateID  string `json:"template_id" validate:"required"`
	SigningMode string `json:"signing_mode"` // parallel, everything else is sequential
	Locale      string `json:"locale"`
	Submitters  []struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Phone string `json:"phone"`
	} `json:"submitters" validate:"required,min=1"` // in the order of the signers in the template
}

type createAnswer struct {
	SubmissionID string `json:"submission_id"`
	TemplateID   string `json:"template_id"`
	Links        []link `json:"links"`
}

// Create sends a document to its signers and returns their links.
// @Summary Create a document and the links to sign it
// @Description Sends a document from the template. Who has an email address gets the link by email if email is configured. The answer has the links of all signers.
// @Tags signing-links
// @Accept json
// @Produce json
// @Param body body createRequest true "Template and signers"
// @Success 201 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 422 {object} map[string]any
// @Router /v1/signing-links [post]
func (h *SigningLinkHandler) Create(c fiber.Ctx) error {
	var req createRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	principal := authz.From(c)
	form, err := h.service.TemplateForm(c.Context(), principal.OrgID, req.TemplateID)
	if err != nil {
		return err
	}
	if len(req.Submitters) != len(form.Roles) {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Invalid submitters count: expected %d, got %d", len(form.Roles), len(req.Submitters)))
	}
	canMail, err := mail.Ready(c.Context())
	if err != nil && !errors.Is(err, queries.ErrSecretUnreadable) { // with this one nothing can be sent, and the links still work
		return err
	}

	in := signing.CreateInput{TemplateID: req.TemplateID, Locale: req.Locale, Send: true}
	for i, submitter := range req.Submitters {
		signer := signing.SignerInput{
			RoleID: form.Roles[i].ID, Name: submitter.Name, Email: submitter.Email, Phone: submitter.Phone,
			Delivery: "link", Position: i + 1,
		}
		if canMail && strings.TrimSpace(submitter.Email) != "" {
			signer.Delivery = "email"
		}
		if req.SigningMode == "parallel" {
			signer.Position = 1
		}
		in.Signers = append(in.Signers, signer)
	}
	document, err := h.service.Create(c.Context(), principal, in, signing.MetaOf(c))
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusCreated, "signing_link_created", createAnswer{
		SubmissionID: document.ID, TemplateID: document.TemplateID, Links: linksOf(document),
	})
}

// List returns the documents of the organization, whoever created them.
// @Summary List documents with their links
// @Description Returns the documents of the organization without drafts, the newest first. The signing links are only for those who may create documents.
// @Tags signing-links
// @Produce json
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size, at most 100" default(20)
// @Success 200 {object} map[string]any
// @Router /v1/signing-links [get]
func (h *SigningLinkHandler) List(c fiber.Ctx) error {
	page, size := max(fiber.Query(c, "page", 1), 1), fiber.Query(c, "page_size", 20)
	if size <= 0 {
		size = 20
	}
	size = min(size, 100)

	principal := authz.From(c)
	ids, err := h.documents.PageOfSent(c.Context(), principal.OrgID, size, (page-1)*size)
	if err != nil {
		return err
	}
	// ponytail: two short queries for each document, up to 200 for the largest page. The web app asks
	// for 5 and 20, and /v1/documents has the list in one query.
	items := make([]listItem, len(ids))
	for i, id := range ids {
		document, err := h.service.Document(c.Context(), principal.OrgID, id)
		if err != nil {
			return err
		}
		items[i] = newListItem(document, principal.Can(authz.DocumentWrite))
	}
	return webutil.Response(c, fiber.StatusOK, "signing_links", map[string]any{"items": items, "page": page, "page_size": size})
}

// Get returns one document with its history.
// @Summary Get a document with its history
// @Description Returns the state and the history of a document of the organization. The signing links are only for those who may create documents.
// @Tags signing-links
// @Produce json
// @Param submission_id path string true "ID of the document"
// @Success 200 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/signing-links/{submission_id} [get]
func (h *SigningLinkHandler) Get(c fiber.Ctx) error {
	document, err := h.document(c)
	if err != nil {
		return err
	}
	principal := authz.From(c)
	journal, err := h.documents.Journal(c.Context(), principal.OrgID, document.ID)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "signing_link", newDetail(document, journal, principal.Can(authz.DocumentWrite)))
}

// DownloadCompletedDocument returns the finished PDF.
// @Summary Download the finished document
// @Description Returns the finished PDF of a document of the organization. 409 file_not_ready until everybody has signed.
// @Tags signing-links
// @Produce application/pdf
// @Param submission_id path string true "ID of the document"
// @Success 200 {file} file
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/signing-links/{submission_id}/document [get]
func (h *SigningLinkHandler) DownloadCompletedDocument(c fiber.Ctx) error {
	document, err := h.document(c)
	if err != nil {
		return err
	}
	path, err := h.files.EnsureCompletedPDF(c.Context(), document.ID)
	if err != nil {
		return err
	}
	return c.Download(path)
}

func (h *SigningLinkHandler) document(c fiber.Ctx) (*signing.Document, error) {
	id, err := webutil.UUIDParam(c, "submission_id")
	if err != nil {
		return nil, err
	}
	return h.service.Document(c.Context(), authz.From(c).OrgID, id)
}
