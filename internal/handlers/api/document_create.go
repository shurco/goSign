package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/pdfimport"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// fieldProblems is what is wrong in fields[] whatever the pages are, by field. It is also asked before
// the work on the files.
func fieldProblems(fields []requestField, signers []signing.SignerInput) map[string]string {
	problems := map[string]string{}
	if len(fields) > docform.MaxFields {
		problems["fields"] = fmt.Sprintf("A document has at most %d fields", docform.MaxFields)
		return problems
	}
	for i, in := range fields {
		id := fmt.Sprintf("fields[%d]", i)
		if !slices.Contains(fieldTypes, in.Type) {
			problems[id+".type"] = "The type is one of " + strings.Join(fieldTypes, ", ")
		}
		if !slices.ContainsFunc(signers, func(s signing.SignerInput) bool { return s.RoleID == in.Signer }) {
			problems[id+".signer"] = "No signer has this role"
		}
	}
	return problems
}

func fieldsRefused(problems map[string]string) error {
	return webutil.NewErrorData(fiber.StatusUnprocessableEntity, webutil.CodeFieldsInvalid,
		"The document cannot be saved", map[string]any{"fields": problems})
}

// formOfFields is the form of a document from files: the roles are those of the signers, and every field
// has one place. The id of a field is fields[i], so that every problem of it names it.
func formOfFields(fields []requestField, signers []signing.SignerInput, pages []docform.Page) (docform.Form, error) {
	form := docform.Form{Version: docform.Version, Pages: pages}
	roles := map[string]bool{}
	for _, signer := range signers {
		if !roles[signer.RoleID] {
			roles[signer.RoleID] = true
			form.Roles = append(form.Roles, docform.Role{ID: signer.RoleID, Name: signer.RoleID})
		}
	}

	problems := fieldProblems(fields, signers)
	if len(fields) > docform.MaxFields {
		fields = nil
	}
	for i, in := range fields {
		id := fmt.Sprintf("fields[%d]", i)
		field := docform.Field{ID: id, Type: in.Type, RoleID: in.Signer, Name: in.Name, Required: in.Required}
		if in.Page < 1 || in.Page > len(pages) {
			problems[id+".page"] = fmt.Sprintf("The document has the pages 1 to %d", len(pages))
		} else {
			field.Places = []docform.Place{{PageID: pages[in.Page-1].ID, X: in.X, Y: in.Y, W: in.W, H: in.H}}
		}
		form.Fields = append(form.Fields, field)
	}
	if len(problems) == 0 {
		problems = docform.ByField(form.CheckShape()) // the places on their pages, the lengths, the counts
	}
	if len(problems) > 0 {
		return docform.Form{}, fieldsRefused(problems)
	}
	return form, nil
}

// createFromFiles makes a document whose pages are those of the files. A request that is refused stores
// neither the document nor a file.
func (h *DocumentHandler) createFromFiles(c fiber.Ctx, in signing.CreateInput, fields []requestField, options pdfimport.Options, uploads []pdfimport.Upload) (*signing.Document, pdfimport.Report, error) {
	p, meta := authz.From(c), signing.MetaOf(c)
	var none pdfimport.Report // of a request that has stored no file
	id := uuid.New()
	if in.ID != "" {
		var err error
		if id, err = uuid.Parse(in.ID); err != nil {
			return nil, none, fiber.NewError(fiber.StatusBadRequest, "The id is not a UUID")
		}
	}
	in.ID = id.String()
	// A repeated request is answered before the work on the files.
	if document, err := h.service.Find(c.Context(), p.OrgID, in.ID); document != nil || err != nil {
		return document, none, err
	}
	// What does not need the pages is refused before the work on them, which only one request does at a time.
	if err := signing.CheckBeforePages(in); err != nil {
		return nil, none, err
	}
	if problems := fieldProblems(fields, in.Signers); len(problems) > 0 {
		return nil, none, fieldsRefused(problems)
	}

	// A wrong tag of a document refuses it, and a tag can only name a signer of the request. A signer is not asked
	// again what a PDF form answers already. Without a signer the pages keep the forms as they look: there is nobody
	// to give their fields to.
	options.Strict, options.BlankOnly, options.OnlySigners = true, true, make([]string, 0, len(in.Signers))
	for _, signer := range in.Signers {
		if !slices.Contains(options.OnlySigners, signer.RoleID) {
			options.OnlySigners = append(options.OnlySigners, signer.RoleID)
		}
	}
	options.Form = options.Form && len(in.Signers) > 0

	ctx, cancel := context.WithTimeout(c.Context(), importTimeLimit)
	defer cancel()
	var document *signing.Document
	report, err := h.importer.Pages(ctx, p.OrgID, "document/"+in.ID, uploads, options, docform.MaxFields-len(fields),
		func(tx pgx.Tx) (done bool, err error) {
			document, err = h.service.Reserve(ctx, tx, p.OrgID, in.ID)
			return document != nil, err
		},
		func(tx pgx.Tx, pages []docform.Page, found pdfimport.Imported) error {
			form, err := formOfFields(fields, in.Signers, pages)
			if err != nil {
				return err
			}
			found.Assign(&form) // the roles of the form are those of the signers, in their order
			in.Form = &form
			document, err = h.service.CreateIn(ctx, tx, p, in, meta)
			return err
		})
	// A request without files has made a document with this id meanwhile. The files of this one are gone again.
	if errors.Is(err, signing.ErrTaken) {
		document, err = h.service.Document(c.Context(), p.OrgID, in.ID)
		return document, none, err
	}
	if err != nil {
		return nil, none, importFailure(c, err)
	}
	return document, report, nil
}

// createdAnswer is a new document with the links of the signers who get no email. Only this answer has
// them, and the journal keeps that the sender had them.
func (h *DocumentHandler) createdAnswer(c fiber.Ctx, document *signing.Document) (documentAnswer, error) {
	answer := newDocumentAnswer(document)
	if document.Status != signing.DocumentSent {
		return answer, nil
	}
	for i, signer := range document.Signers {
		if signer.Delivery != "link" || signer.Status == signing.SignerSigned {
			continue
		}
		link, err := h.service.Link(c.Context(), authz.From(c), signer.ID, signing.MetaOf(c))
		if err != nil {
			return answer, err
		}
		answer.Signers[i].SigningURL = link
	}
	return answer, nil
}
