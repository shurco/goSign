package signing

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/pkg/utils/webutil"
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
	if form, err = s.prepare(ctx, draft, form); err != nil {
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

// prepare does what must not happen in a transaction: it checks the draft, the settings of the
// mail and the files. It returns the form with the hashes of its pages.
func (s *Service) prepare(ctx context.Context, draft *Document, form docform.Form) (docform.Form, error) {
	problems := s.problems(draft, form)
	form.Pages = slices.Clone(form.Pages)
	for i := range form.Pages {
		hash, err := s.pageHash(ctx, draft, form.Pages[i].FileID)
		if errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, docform.Problem{Message: fmt.Sprintf("The file of page %d is missing", i+1)})
			continue
		}
		if err != nil {
			return docform.Form{}, fmt.Errorf("signing: hash page %d: %w", i+1, err)
		}
		form.Pages[i].SHA256 = hex.EncodeToString(hash)
	}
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

// pageHash gives fs.ErrNotExist also for the page of another organization: a form without a
// template comes from the client and can name any file.
func (s *Service) pageHash(ctx context.Context, draft *Document, fileID string) ([]byte, error) {
	if draft.Form != nil {
		own, err := ownsPage(ctx, s.pool, draft.OrganizationID, fileID)
		if err != nil {
			return nil, err
		}
		if !own {
			return nil, fs.ErrNotExist
		}
	}
	return s.opts.PageHash(ctx, fileID)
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
	return append(problems, form.Check(positions)...)
}

// problemsError has the texts by the id of the field, and those of the document under "".
func problemsError(problems []docform.Problem) error {
	texts := map[string][]string{}
	for _, problem := range problems {
		texts[problem.FieldID] = append(texts[problem.FieldID], problem.Message)
	}
	fields := make(map[string]string, len(texts))
	for id, list := range texts {
		fields[id] = strings.Join(list, "; ")
	}
	return fieldsInvalid("The document cannot be sent yet", fields)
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
