package legacy

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/files"
	public "github.com/shurco/gosign/internal/handlers/public"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// SignHandler is /v1/public/sign, the old addresses of /v1/sign.
type SignHandler struct {
	service *signing.Service
	sign    *public.SignHandler
	pages   *queries.FileQueries
	store   *files.Store
}

// NewSignHandler creates the handler.
func NewSignHandler(service *signing.Service, sign *public.SignHandler, pages *queries.FileQueries, store *files.Store) *SignHandler {
	return &SignHandler{service: service, sign: sign, pages: pages, store: store}
}

// RegisterRoutes registers the routes. The slug of the old links is the token of the new ones.
func (h *SignHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/sign/:token", h.Get)
	router.Post("/sign/:token/open", answering("opened", h.sign.Open))
	router.Post("/sign/:token/update", answering("updated", h.sign.Identify))
	router.Post("/sign/:token/complete", answering("completed", h.Complete))
	router.Post("/sign/:token/decline", answering("declined", h.sign.Decline))
	router.Get("/sign/:token/document", h.sign.File)
}

// answering runs the handler and gives the answer of the old address in the place of its own.
func answering(message string, run fiber.Handler) fiber.Handler {
	return func(c fiber.Ctx) error {
		if err := run(c); err != nil {
			return err
		}
		return webutil.Response(c, fiber.StatusOK, message, map[string]any{"slug": c.Params("token")})
	}
}

type completeRequest struct {
	Fields  map[string]any  `json:"fields" validate:"required"` // answers by field id
	Consent signing.Consent `json:"consent"`                    // to the text that the signer saw
}

// Complete signs the document.
// @Summary Sign a document
// @Description As /v1/sign/{token}/complete, with fields in the place of values.
// @Tags public-signing
// @Accept json
// @Produce json
// @Param token path string true "Token of the link"
// @Param body body completeRequest true "Answers and consent"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Failure 413 {object} map[string]any "The request is larger than 6 MB"
// @Failure 422 {object} map[string]any
// @Router /v1/public/sign/{token}/complete [post]
func (h *SignHandler) Complete(c fiber.Ctx) error {
	var req completeRequest
	if err := h.sign.Read(c, &req); err != nil {
		return err
	}
	meta, err := h.sign.Locate(c)
	if err != nil {
		return err
	}
	in := signing.CompleteInput{Values: req.Fields, Consent: req.Consent}
	return h.service.Complete(c.Context(), c.Params("token"), in, meta)
}

// pageAnswer is the document for the signer whose turn it is.
type pageAnswer struct {
	Template         *models.Template      `json:"template"`
	Submitter        models.Submitter      `json:"submitter"`
	SubmissionStatus string                `json:"submission_status"`
	Answers          map[string]any        `json:"answers"` // of the signers before
	Draft            map[string]any        `json:"draft"`
	Consent          *signing.ConsentTexts `json:"consent"`
}

// finishedAnswer is what the page shows of a finished or declined signing. The link is on paper
// copies of old documents, so any reader can ask for it.
type finishedAnswer struct {
	Template             finishedTemplate `json:"template"`
	Submitter            finishedSigner   `json:"submitter"`
	SubmissionStatus     string           `json:"submission_status"`
	CompletedDocumentURL string           `json:"completed_document_url,omitempty"`
}

type finishedTemplate struct {
	Name string `json:"name"`
}

type finishedSigner struct {
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	DeclinedAt  *time.Time `json:"declined_at,omitempty"`
}

// Get returns the document for the signing page.
// @Summary Get a document to sign
// @Description Returns the template and the signer. Once the signer has signed or the document is completed or declined: only the names, the status, the dates and the address of the finished document. 409 not_your_turn before the turn of the signer, with title and sender in data. 410 expired or voided.
// @Tags public-signing
// @Produce json
// @Param token path string true "Token of the link"
// @Success 200 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Router /v1/public/sign/{token} [get]
func (h *SignHandler) Get(c fiber.Ctx) error {
	token := c.Params("token")
	view, err := h.service.View(c.Context(), token)
	if err != nil {
		return err
	}
	switch {
	case view.Status == signing.DocumentExpired || view.Status == signing.DocumentVoided:
		return webutil.NewError(fiber.StatusGone, view.Status, "The document is "+view.Status) // the states are the codes
	case view.Form != nil:
		answer := newPage(view, token)
		if answer.Template.Documents, err = h.documents(c.Context(), view.OrganizationID, answer.Template.Schema); err != nil {
			return err
		}
		return webutil.Response(c, fiber.StatusOK, "ok", answer)
	case view.Status == signing.DocumentSent && view.Signer.Status == signing.SignerWaiting:
		return webutil.NewErrorData(fiber.StatusConflict, webutil.CodeNotYourTurn, "It is not your turn yet: other people sign the document first",
			map[string]any{"title": view.Title, "sender": view.Sender})
	}
	return webutil.Response(c, fiber.StatusOK, "ok", newFinished(view, token))
}

func newFinished(view *signing.View, token string) finishedAnswer {
	signer := view.Signer
	answer := finishedAnswer{
		Template:         finishedTemplate{Name: view.Title},
		Submitter:        finishedSigner{signer.Name, signerStatus(signer.Status), utc(signer.SignedAt), utc(signer.DeclinedAt)},
		SubmissionStatus: view.Status,
	}
	switch view.Status {
	case signing.DocumentSent: // this signer has signed, the others have not
		answer.SubmissionStatus = inProgress
	case signing.DocumentCompleted:
		answer.CompletedDocumentURL = "/public/sign/" + token + "/document"
	}
	return answer
}

func newPage(view *signing.View, token string) pageAnswer {
	template, signer := docform.ToTemplate(*view.Form), view.Signer
	for i := range template.Fields {
		if template.Fields[i].SubmitterID == signer.RoleID { // the page looks for its fields by the id of the signer
			template.Fields[i].SubmitterID = signer.ID
		}
	}
	answer := pageAnswer{
		Template: template,
		Submitter: models.Submitter{
			ID: signer.ID, Name: signer.Name, Email: signer.Email, Phone: signer.Phone, Slug: token,
			Status: models.SubmitterStatus(signerStatus(signer.Status)), SubmissionID: view.DocumentID, OpenedAt: utc(signer.OpenedAt),
		},
		SubmissionStatus: pending, Answers: view.Answers, Draft: view.Draft, Consent: view.Consent,
	}
	// A signer does not hear what others do at the same time.
	if signer.Status == signing.SignerOpened || len(view.Answers) > 0 {
		answer.SubmissionStatus = inProgress
	}
	return answer
}

// documents are the pictures of the pages of the organization in the schema.
func (h *SignHandler) documents(ctx context.Context, orgID string, schema []models.Schema) ([]models.Document, error) {
	ids := make([]string, len(schema))
	for i, page := range schema {
		ids[i] = page.AttachmentID
	}
	documents, err := h.pages.PageDocuments(ctx, orgID, ids)
	if err != nil {
		return nil, err
	}
	h.store.Address(documents)
	return documents, nil
}
