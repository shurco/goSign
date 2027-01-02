package api

import (
	"cmp"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/idempotency"
	"github.com/shurco/firmisto/internal/pdfimport"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// answer returns the document as it is after a change.
func (h *DocumentHandler) answer(c fiber.Ctx, id string) error {
	document, err := h.service.Document(c.Context(), authz.From(c).OrgID, id)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "document", newDocumentAnswer(document))
}

// Create makes a document
// @Summary Create a document
// @Description Makes a draft from a template, from a form or from PDF files (files[].content_base64, or multipart with parts file and the JSON in data) with fields[]. Without expires_at the deadline is the one of the organization, 30 days if nobody has changed it, and null is no deadline. Without reminder_days the reminders are those of the organization, 3 and 7 days after the invitation and one the day before the deadline. The answer of a sent document has signing_url of the signers with the delivery link. The fields of PDF forms and the tags in the text of the files (docs/TEXT_TAGS.md) become fields too, and import turns either off. A tag names a signer by role_id or by their number in the list. With send it is sent at once, and if that is not possible, nothing is stored. The position of the signers is 1, 2, 3 for one after another and 1, 1, 1 for all at the same time. Without positions they sign in the order of the list. A request that is repeated with the same id returns the document of the first one and changes nothing.
// @Tags Documents
// @Accept json,mpfd
// @Produce json
// @Param Idempotency-Key header string false "Repeating the request with the same key and body within 24 hours returns the first answer, with the header Idempotency-Replayed"
// @Param body body createDocumentRequest true "Document"
// @Success 201 {object} documentAnswer
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any "The organization has no such template"
// @Failure 409 {object} map[string]any "idempotency_in_progress: the first request with this Idempotency-Key still runs"
// @Failure 413 {object} map[string]any "The request without its files is larger than 4 MB"
// @Failure 422 {object} map[string]any "fields_invalid: data.fields has a text for each field, and for the document under an empty key. pdf_*: a file cannot be used. tags_invalid: data.problems has the wrong tags. idempotency_key_reused: the Idempotency-Key belongs to another request"
// @Failure 503 {object} map[string]any "Email is not configured, or rate_limited: the server is busy with other files"
// @Router /v1/documents [post]
func (h *DocumentHandler) Create(c fiber.Ctx) error {
	request, uploads, err := readCreate(c)
	if err != nil {
		return err
	}
	in := request.input()
	in.ID, in.Send = cmp.Or(request.ID, idempotency.ResourceID(c)), request.Send

	var document *signing.Document
	var report pdfimport.Report
	switch {
	case len(uploads) > 0 && (in.TemplateID != "" || in.Form != nil):
		return fiber.NewError(fiber.StatusBadRequest, "A document has files, a template or a form, and only one of them")
	case len(uploads) > 0:
		document, report, err = h.createFromFiles(c, in, request.Fields, request.Import.options(), uploads)
	case len(request.Fields) > 0:
		return fiber.NewError(fiber.StatusBadRequest, "fields go with files: a template and a form have their own")
	default:
		document, err = h.service.Create(c.Context(), authz.From(c), in, signing.MetaOf(c))
	}
	if err != nil {
		return err
	}
	answer, err := h.createdAnswer(c, document)
	if err != nil {
		return err
	}
	answer.Warnings, answer.Import = report.Warnings, report.Summary
	return webutil.Response(c, fiber.StatusCreated, "document", answer)
}

// Update changes a draft, or the terms of a sent document
// @Summary Change a document
// @Description What the body does not name stays as it is, null clears it. A new list of signers replaces the old one, and signers get new ids with every change. A form takes the place of the template, and the other way round. A document that was sent takes only expires_at, which must be in the future, reminder_days, external_id and metadata: its signatures stay. metadata replaces the old object.
// @Tags Documents
// @Accept json
// @Produce json
// @Param id path string true "Document ID"
// @Param body body documentRequest true "What to change"
// @Success 200 {object} documentAnswer
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any "already_sent, or draft_changed: somebody has changed the draft at the same moment"
// @Failure 413 {object} map[string]any "The request is larger than 4 MB"
// @Failure 410 {object} map[string]any "The deadline of the sent document has passed, or it was withdrawn"
// @Failure 422 {object} map[string]any "fields_invalid: the form is over a limit, or expires_at or reminder_days is wrong"
// @Router /v1/documents/{id} [patch]
func (h *DocumentHandler) Update(c fiber.Ctx) error {
	if err := checkFormBody(c); err != nil {
		return err
	}
	draft, err := h.document(c)
	if err != nil {
		return err
	}
	if draft.Status != signing.DocumentDraft {
		return h.updateSent(c, draft)
	}
	in, err := patchOf(draft, c.Body())
	if err != nil {
		return err
	}
	updated, err := h.service.UpdateDraft(c.Context(), authz.From(c), draft, in)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "document", newDocumentAnswer(updated))
}

// Send sends a draft
// @Summary Send a draft
// @Description Copies the form, so that later changes of the template do not matter, and invites the first signers. A document that is not a draft any more answers 409 with its state in data.status, and nothing is sent again.
// @Tags Documents
// @Produce json
// @Param id path string true "Document ID"
// @Success 200 {object} documentAnswer
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any "already_sent, completed, declined, expired or voided, with data.status. draft_changed"
// @Failure 422 {object} map[string]any "fields_invalid: what is missing"
// @Failure 503 {object} map[string]any "Email is not configured"
// @Router /v1/documents/{id}/send [post]
func (h *DocumentHandler) Send(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	if err := h.service.Send(c.Context(), authz.From(c), id, signing.MetaOf(c)); err != nil {
		return h.refusedByState(c, id, err, signing.DocumentDraft)
	}
	return h.answer(c, id)
}

type voidRequest struct {
	Reason string `json:"reason"`
}

// Void withdraws a document
// @Summary Withdraw a document
// @Description Nobody can sign it any more. A document that was sent needs a reason, a draft does not. A document that is finished, withdrawn or expired answers 409 with its state in data.status.
// @Tags Documents
// @Accept json
// @Produce json
// @Param id path string true "Document ID"
// @Param body body voidRequest false "Reason, at most 1000 characters"
// @Success 200 {object} documentAnswer
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any "completed, declined, expired or voided, with data.status"
// @Router /v1/documents/{id}/void [post]
func (h *DocumentHandler) Void(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var request voidRequest
	if err := webutil.BindOptionalJSON(c, &request); err != nil {
		return err
	}
	if err := h.service.Void(c.Context(), authz.From(c), id, request.Reason, signing.MetaOf(c)); err != nil {
		return h.refusedByState(c, id, err, signing.DocumentDraft, signing.DocumentSent)
	}
	return h.answer(c, id)
}

type remindRequest struct {
	SignerIDs []string `json:"signer_ids"`
}

// Remind asks signers again
// @Summary Remind signers
// @Description Emails the link again. Without signer_ids everybody gets it whose turn it is and who gets emails. If one of the signers cannot be reminded now, nobody is. The next reminder is possible after 5 minutes.
// @Tags Documents
// @Accept json
// @Produce json
// @Param id path string true "Document ID"
// @Param body body remindRequest false "Signers"
// @Success 200 {object} documentAnswer
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Failure 429 {object} map[string]any "too_soon"
// @Failure 503 {object} map[string]any "Email is not configured"
// @Router /v1/documents/{id}/remind [post]
func (h *DocumentHandler) Remind(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var request remindRequest
	if err := webutil.BindOptionalJSON(c, &request); err != nil {
		return err
	}
	if err := h.service.Remind(c.Context(), authz.From(c), id, request.SignerIDs, signing.MetaOf(c)); err != nil {
		return err
	}
	return h.answer(c, id)
}

// Seal asks for the finished file again
// @Summary Make the finished file again
// @Description The worker makes the file after the last signature and tries it for more than a day. After that the journal has document.seal_failed with the reason, and this starts it again. If the worker waits for its next try, it tries now. sealed of the document tells when the file is there.
// @Tags Documents
// @Produce json
// @Param id path string true "Document ID"
// @Success 202 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any "completed: the document already has its file. file_not_ready: not everybody has signed"
// @Router /v1/documents/{id}/seal [post]
func (h *DocumentHandler) Seal(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	if err := h.service.Reseal(c.Context(), authz.From(c), id); err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusAccepted, "sealing", nil)
}

type updateSignerRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"` // of the new person. Empty keeps the old one only if name and email stay
}

// UpdateSigner changes the name and the address of a signer
// @Summary Correct a signer
// @Description Changes the name, the email address and the phone number of a signer of a document that was sent. The old link stops working. A signer with the delivery email gets a new invitation when it is their turn. With the delivery link the sender has to ask for the new link and pass it on. The signers of a draft change with the draft.
// @Tags Documents
// @Accept json
// @Produce json
// @Param id path string true "Document ID"
// @Param signer_id path string true "Signer ID"
// @Param body body updateSignerRequest true "Name and address are required. Without phone the old number stays only if both are the same as before"
// @Success 200 {object} signerAnswer
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 410 {object} map[string]any
// @Router /v1/documents/{id}/signers/{signer_id} [patch]
func (h *DocumentHandler) UpdateSigner(c fiber.Ctx) error {
	signer, err := h.signer(c)
	if err != nil {
		return err
	}
	var request updateSignerRequest
	if err := webutil.BindJSON(c, &request); err != nil {
		return err
	}
	if err := h.service.UpdateSigner(c.Context(), authz.From(c), signer.ID, request.Name, request.Email, request.Phone, signing.MetaOf(c)); err != nil {
		return err
	}
	if signer, err = h.signer(c); err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "signer", newSignerAnswer(signer))
}

// Link gives the link of a signer
// @Summary Get the link of a signer
// @Description Returns the address where the signer signs. Whoever has it can sign, so the journal keeps who asked for it.
// @Tags Documents
// @Produce json
// @Param id path string true "Document ID"
// @Param signer_id path string true "Signer ID"
// @Success 200 {object} object{link=string}
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any "The document is not sent yet"
// @Router /v1/documents/{id}/signers/{signer_id}/link [post]
func (h *DocumentHandler) Link(c fiber.Ctx) error {
	signer, err := h.signer(c)
	if err != nil {
		return err
	}
	link, err := h.service.Link(c.Context(), authz.From(c), signer.ID, signing.MetaOf(c))
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "link", map[string]any{"link": link})
}
