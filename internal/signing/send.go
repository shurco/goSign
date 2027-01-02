package signing

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	deliveryEmail = "email" // the other one is link: the sender passes it on

	msgLate = "The deadline has already passed"
)

var errDraftChanged = webutil.NewError(fiber.StatusConflict, webutil.CodeDraftChanged, "Somebody has just changed the document. Check it and try again.")

// Send freezes the form of a draft and invites the signers whose turn comes first. If it is
// refused, the document stays a draft.
func (s *Service) Send(ctx context.Context, p authz.Principal, docID string, m Meta) error {
	draft, err := loadDocument(ctx, s.pool, p.OrgID, docID)
	if err != nil {
		return err
	}
	if err := checkState(draft.Status, DocumentDraft); err != nil {
		return err
	}
	form, err := s.formOf(ctx, draft)
	if err != nil {
		return err
	}
	if form, err = s.prepare(ctx, draft, form, s.opts.Pages); err != nil {
		return err
	}

	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		doc, err := lockDocument(ctx, tx, p.OrgID, docID)
		if err != nil {
			return err
		}
		if err := checkState(doc.Status, DocumentDraft); err != nil {
			return err
		}
		if !doc.UpdatedAt.Equal(draft.UpdatedAt) { // the form that was checked may be an old one
			return errDraftChanged
		}
		return s.send(ctx, tx, p, doc, form, m)
	})
}

// pagesOf is Options.Pages.
type pagesOf func(ctx context.Context, orgID string, ids []string) (map[string]queries.File, error)

// prepare does what is best done outside of a transaction: it checks the draft, the settings of the
// mail and the pages. It returns the form with the hashes of its pages.
func (s *Service) prepare(ctx context.Context, draft *Document, form docform.Form, read pagesOf) (docform.Form, error) {
	problems := s.problems(draft, form)
	pageProblems, err := checkPages(ctx, draft.OrganizationID, &form, read)
	if err != nil {
		return docform.Form{}, err
	}
	problems = append(problems, pageProblems...)
	if len(problems) > 0 {
		return docform.Form{}, problemsError(problems)
	}
	if slices.ContainsFunc(draft.Signers, func(signer Signer) bool { return signer.Delivery == deliveryEmail }) {
		if err := mail.Require(ctx); err != nil {
			return docform.Form{}, err
		}
	}
	return form, nil
}

// checkPages finds what is wrong with the pages and with the texts that go on them. It puts into the form
// the hash of every page, which the store has calculated when it wrote the file. A form without a template
// comes from the client and can name any file: only the pages of the own organization are found.
func checkPages(ctx context.Context, orgID string, form *docform.Form, read pagesOf) ([]docform.Problem, error) {
	form.Pages = slices.Clone(form.Pages)
	ids := pageFiles(*form)
	pages, err := read(ctx, orgID, ids)
	if err != nil {
		return nil, fmt.Errorf("signing: read the pages: %w", err)
	}

	var problems []docform.Problem
	// A file field needs no place, so a form can pass every other check without a page to seal.
	if len(ids) == 0 {
		problems = append(problems, docform.Problem{Message: "The document has no pages"})
	}
	var size int64
	for i, id := range ids {
		file, found := pages[id]
		if !found {
			problems = append(problems, docform.Problem{Message: fmt.Sprintf("The file of page %d is missing", i+1)})
			continue
		}
		size += file.Size
		form.Pages[i].SHA256 = hex.EncodeToString(file.SHA256)
	}
	if len(problems) == 0 {
		problems = checkFixedTexts(*form, pageSizes(*form, pages))
	}
	if len(ids) > files.MaxPages {
		problems = append(problems, docform.Problem{Message: fmt.Sprintf("The document has more than %d pages", files.MaxPages)})
	}
	if size > files.MaxPagesSize {
		problems = append(problems, docform.Problem{Message: fmt.Sprintf("The pages of the document are larger than %d MB together", files.MaxPagesSize>>20)})
	}
	return problems, nil
}

// problems are the reasons why a draft cannot be sent. Those of the document have no field.
func (s *Service) problems(draft *Document, form docform.Form) []docform.Problem {
	var problems []docform.Problem
	add := func(format string, args ...any) {
		problems = append(problems, docform.Problem{Message: fmt.Sprintf(format, args...)})
	}

	if draft.late(s.opts.Now()) {
		add(msgLate)
	}
	if len(draft.Signers) == 0 {
		add("The document has no signers")
	}
	positions := make(map[string]int, len(draft.Signers))
	for _, signer := range draft.Signers {
		positions[signer.RoleID] = signer.Position
		name := signer.Name
		if i := slices.IndexFunc(form.Roles, func(role docform.Role) bool { return role.ID == signer.RoleID }); i < 0 {
			add("The form has no signer %q", signer.RoleID)
		} else {
			name = cmp.Or(name, form.Roles[i].Name)
		}
		if signer.Delivery == deliveryEmail && signer.Email == "" {
			add("Signer %q has no email address", cmp.Or(name, signer.RoleID))
		}
	}
	for _, role := range form.Roles {
		if _, found := positions[role.ID]; !found {
			add("Nobody signs as %q", role.Name)
		}
	}
	problems = append(problems, checkUploads(form)...)
	return append(problems, form.Check(positions)...)
}

// problemsError has the texts by the id of the field, and those of the document under "".
func problemsError(problems []docform.Problem) error {
	return fieldsInvalid("The document cannot be sent yet", docform.ByField(problems))
}

// fieldsInvalid is a refusal with a text for each field.
func fieldsInvalid(message string, fields map[string]string) error {
	return webutil.NewErrorData(fiber.StatusUnprocessableEntity, webutil.CodeFieldsInvalid, message, map[string]any{"fields": fields})
}

// send changes a locked draft that has passed prepare into a sent document. Every signer gets a
// token, also those whose turn comes later.
func (s *Service) send(ctx context.Context, tx pgx.Tx, p authz.Principal, doc *Document, form docform.Form, m Meta) error {
	e := entry{Type: EventDocumentSent, At: s.opts.Now(), Meta: m}
	if doc.late(e.At) { // it can pass after prepare, while the files are read
		return problemsError([]docform.Problem{{Message: msgLate}})
	}
	form.Version, form.Title, form.Locale = docform.Version, doc.Title, doc.Locale
	if form.Timezone == "" {
		var err error
		if form.Timezone, err = loadTimezone(ctx, tx, doc.OrganizationID); err != nil {
			return err
		}
	}
	snapshot, err := json.Marshal(form)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(snapshot)
	if err := markSent(ctx, tx, doc.ID, snapshot, hash[:], e.At); err != nil {
		return err
	}
	doc.Status = DocumentSent

	sent := sentData{SnapshotSHA256: hex.EncodeToString(hash[:])}
	for _, signer := range doc.Signers {
		if _, err := setToken(ctx, tx, signer.ID, signer.tokenVersion); err != nil {
			return err
		}
		sent.Signers = append(sent.Signers, sentSigner{
			ID: signer.ID, RoleID: signer.RoleID, Position: signer.Position, Name: signer.Name, Email: signer.Email,
		})
	}
	e.Data = sent
	if e.Actor, err = loadActor(ctx, tx, p); err != nil {
		return err
	}
	if err := doc.record(ctx, tx, e); err != nil {
		return err
	}
	if doc.ExpiresAt != nil {
		if err := jobs.Enqueue(ctx, tx, jobs.KindDocumentExpire, jobs.DocumentExpire{DocumentID: doc.ID}, *doc.ExpiresAt); err != nil {
			return err
		}
	}
	if err := invite(ctx, tx, doc, e); err != nil {
		return err
	}
	_, err = announce(ctx, tx, doc, channels{})
	return err
}
