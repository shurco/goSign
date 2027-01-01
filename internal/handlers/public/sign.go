package handlers

import (
	"sync"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/geolocation"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// maxSignBody is the largest request of a signer in bytes. The answers of a signer may have 5 MB,
// the rest is for the JSON around them. The limit of the server is for files.
const maxSignBody = 6 << 20

// GeoLocator resolves an IP address to a human-readable location.
// Implemented by the worker gRPC adapter (internal/rpc/workerclient).
type GeoLocator interface {
	GetLocation(ip string) *geolocation.Location
}

// SignHandler is what a signer can do with a document. The token of the link is the only proof, so
// an unknown one gets the same 404 from every route, whatever else is wrong with the request.
type SignHandler struct {
	service *signing.Service
	files   *files.Store
	geo     GeoLocator
	engine  *engine.Engine
	places  chan struct{} // taken by the requests for the document that are here
	signers sync.Map      // the tokens that ask for the document, each at most once
	turn    chan struct{} // taken by whoever has a large file in memory
}

// NewSignHandler creates the handler. turn has room for one: whoever has it may have a large file in memory.
func NewSignHandler(service *signing.Service, files *files.Store, geo GeoLocator, e *engine.Engine, turn chan struct{}) *SignHandler {
	return &SignHandler{
		service: service, files: files, geo: geo,
		engine: e, places: make(chan struct{}, documentPlaces), turn: turn,
	}
}

// KeepPrivate keeps the pages of a signer out of every cache, and their address out of the requests
// to other sites. It goes before all other handlers, so that errors have the headers too.
func KeepPrivate(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set(fiber.HeaderReferrerPolicy, "no-referrer")
	return c.Next()
}

type draftAnswersRequest struct {
	Values map[string]any `json:"values" validate:"required"` // answers by field id
}

// SaveDraft keeps the answers so far
// @Summary Save the answers so far
// @Description Replaces the draft of the signer. Checks only the size.
// @Tags sign
// @Accept json
// @Produce json
// @Param token path string true "Token of the link"
// @Param body body draftAnswersRequest true "Answers by field id"
// @Success 200 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Failure 413 {object} map[string]any "The request is larger than 6 MB"
// @Failure 422 {object} map[string]any
// @Router /v1/sign/{token}/draft [put]
func (h *SignHandler) SaveDraft(c fiber.Ctx) error {
	var req draftAnswersRequest
	if err := h.read(c, &req); err != nil {
		return err
	}
	if err := h.service.SaveDraft(c.Context(), c.Params("token"), req.Values); err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "saved", nil)
}

// identifyRequest has no validate tags: signing checks both.
type identifyRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Identify stores who signs
// @Summary Set the name and the email address
// @Description For a signer of whom the sender did not know both. Who gives another address than the sender gets the link there, and emails from then on, if email is configured. 409 already_identified if the sender gave both.
// @Tags sign
// @Accept json
// @Produce json
// @Param token path string true "Token of the link"
// @Param body body identifyRequest true "Name and email address"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Failure 413 {object} map[string]any "The request is larger than 6 MB"
// @Router /v1/sign/{token}/identify [post]
func (h *SignHandler) Identify(c fiber.Ctx) error {
	var req identifyRequest
	if err := h.read(c, &req); err != nil {
		return err
	}
	if err := h.service.Identify(c.Context(), c.Params("token"), req.Name, req.Email, signing.MetaOf(c)); err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "identified", nil)
}

// Open keeps that the signer has seen the document
// @Summary Mark the document as opened
// @Description The page sends it when a person looks at the document. The second time it changes nothing. The request has no body.
// @Tags sign
// @Produce json
// @Param token path string true "Token of the link"
// @Success 200 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Router /v1/sign/{token}/open [post]
func (h *SignHandler) Open(c fiber.Ctx) error {
	if err := h.service.Open(c.Context(), c.Params("token"), signing.MetaOf(c)); err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "opened", nil)
}

type signRequest struct {
	Values  map[string]any  `json:"values" validate:"required"` // answers by field id
	Consent signing.Consent `json:"consent"`                    // to the text that the signer saw
}

// Complete signs the document
// @Summary Sign the document
// @Description Checks and stores the answers. Then it is the turn of the next signers, or the document is completed. The same answers a second time are a success. data has signed_at, signature_ids, next_signer (empty if there is none or the name is unknown), completed and mailed (the finished document will be sent to the signer's address). 422 fields_invalid has a text for each wrong field in data.fields, 422 consent_required means there is no consent to a known text, 422 name_required that the signer has no name yet.
// @Tags sign
// @Accept json
// @Produce json
// @Param token path string true "Token of the link"
// @Param body body signRequest true "Answers and consent"
// @Success 200 {object} signing.Receipt
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Failure 413 {object} map[string]any "The request is larger than 6 MB"
// @Failure 422 {object} map[string]any
// @Router /v1/sign/{token}/complete [post]
func (h *SignHandler) Complete(c fiber.Ctx) error {
	var req signRequest
	if err := h.read(c, &req); err != nil {
		return err
	}
	meta, err := h.locate(c)
	if err != nil {
		return err
	}
	in := signing.CompleteInput{Values: req.Values, Consent: req.Consent}
	if err := h.service.Complete(c.Context(), c.Params("token"), in, meta); err != nil {
		return err
	}
	receipt, err := h.service.Receipt(c.Context(), c.Params("token"))
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "signed", receipt)
}

type declineRequest struct {
	Reason string `json:"reason"`
}

// Decline refuses to sign
// @Summary Decline to sign
// @Description Closes the document for everybody. The reason and the whole body may be missing.
// @Tags sign
// @Accept json
// @Produce json
// @Param token path string true "Token of the link"
// @Param body body declineRequest false "Reason"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Failure 413 {object} map[string]any "The request is larger than 6 MB"
// @Router /v1/sign/{token}/decline [post]
func (h *SignHandler) Decline(c fiber.Ctx) error {
	var req declineRequest
	if len(c.Body()) > 0 {
		if err := h.read(c, &req); err != nil {
			return err
		}
	}
	meta, err := h.locate(c)
	if err != nil {
		return err
	}
	if err := h.service.Decline(c.Context(), c.Params("token"), req.Reason, meta); err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "declined", nil)
}

// File returns the finished PDF
// @Summary Download the finished document
// @Description Returns the PDF with all answers and a page about the signatures. 409 file_not_ready until everybody has signed and the worker has made the file, and for a document that was declined, expired or voided. 409 seal_failed if the worker has given up.
// @Tags sign
// @Produce application/pdf
// @Param token path string true "Token of the link"
// @Success 200 {file} file
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/sign/{token}/file [get]
func (h *SignHandler) File(c fiber.Ctx) error {
	view, err := h.view(c)
	if err != nil {
		return err
	}
	return view.Finished.Serve(c, h.files)
}

func (h *SignHandler) view(c fiber.Ctx) (*signing.View, error) {
	return h.service.View(c.Context(), c.Params("token"))
}

// read decodes the body. Only who has a known token learns what is wrong with it.
func (h *SignHandler) read(c fiber.Ctx, body any) error {
	err := bindSmall(c, body)
	if err == nil {
		return nil
	}
	if _, unknown := h.view(c); unknown != nil {
		return unknown
	}
	return err
}

// bindSmall is BindJSON for a request of a signer, which has a lower limit than an upload.
func bindSmall(c fiber.Ctx, body any) error {
	if len(c.Body()) > maxSignBody {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "The request is larger than 6 MB")
	}
	return webutil.BindJSON(c, body)
}

// locate is where the request came from, with the place. It asks the worker only for a known token.
func (h *SignHandler) locate(c fiber.Ctx) (signing.Meta, error) {
	if _, err := h.view(c); err != nil {
		return signing.Meta{}, err
	}
	meta := signing.MetaOf(c)
	if found := h.geo.GetLocation(meta.IP); found != nil {
		meta.Location = found.Full
	}
	return meta, nil
}

// RegisterRoutes registers the routes of a signer.
func (h *SignHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/:token", h.Get)
	router.Get("/:token/logo", h.Logo)
	router.Put("/:token/draft", h.SaveDraft)
	router.Post("/:token/identify", h.Identify)
	router.Post("/:token/open", h.Open)
	router.Post("/:token/complete", h.Complete)
	router.Post("/:token/decline", h.Decline)
	router.Get("/:token/file", h.File)
	router.Post("/:token/files", h.Attach)
	router.Get("/:token/document", h.Document)
}
