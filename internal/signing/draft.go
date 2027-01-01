package signing

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

var errTemplateNotFound = webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Template not found")

// SignerInput is a signer of a draft. The Position is 1, 2, 3 for signers one after another and
// 1, 1, 1 for signers at the same time. Without positions they sign in the order of the list.
type SignerInput struct {
	RoleID   string `json:"role_id" validate:"required"`
	Name     string `json:"name"`
	Email    string `json:"email" validate:"omitempty,email"`
	Phone    string `json:"phone"`
	Delivery string `json:"delivery" validate:"oneof=email link"`
	Position int    `json:"position"`
}

// CreateInput is a whole draft. It has a TemplateID or a Form, and not both.
type CreateInput struct {
	ID         string // chosen by the client, so that a repeated request makes no second document
	TemplateID string
	Form       *docform.Form
	Title      string // of the template or the form if empty
	Message    string
	Locale     string // of the organization if empty
	ExpiresAt  *time.Time
	NoDeadline bool // with a nil ExpiresAt: none, and not the default of the organization
	// ReminderDays are the days after an invitation for a reminder, empty for none. A new document
	// with nil takes those of the organization.
	ReminderDays []int
	Signers      []SignerInput `validate:"dive"`
	Send         bool          // send it at once; if that is refused, nothing is stored
	// Values is where the signing page starts, see docform.Form.Prefill. The document keeps them in a form of
	// its own, so a later change of the template does not matter to it.
	Values map[string]any

	// CopiedFrom is the template that Form was copied from, for CreateIn. The caller has checked that it is
	// of the organization.
	CopiedFrom string

	// What a program keeps with its document.
	ExternalID string         `validate:"max=255"`
	Metadata   map[string]any // at most maxMetadata bytes of JSON
}

// maxMetadata is the longest metadata of a document in bytes of JSON.
const maxMetadata = 16 << 10

func checkMetadata(metadata map[string]any) error {
	if data, err := json.Marshal(metadata); err != nil || len(data) > maxMetadata {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("metadata is larger than %d KB", maxMetadata>>10))
	}
	return nil
}

// Create makes a draft, or a sent document with in.Send. If the organization already has a
// document with in.ID, it returns that one and changes nothing.
func (s *Service) Create(ctx context.Context, p authz.Principal, in CreateInput, m Meta) (*Document, error) {
	if in.ID == "" {
		in.ID = uuid.NewV4().String()
	} else {
		id, err := uuid.Parse(in.ID)
		if err != nil {
			return nil, fiber.NewError(fiber.StatusBadRequest, "The id is not a UUID")
		}
		in.ID = id.String()
		if existing, err := loadDocument(ctx, s.pool, p.OrgID, in.ID); !errors.Is(err, errNotFound) {
			return existing, err
		}
	}

	if err := s.applyDefaults(ctx, s.pool, p.OrgID, &in); err != nil {
		return nil, err
	}
	draft, form, err := s.newDraft(ctx, p.OrgID, in)
	if err != nil {
		return nil, err
	}
	draft.ID, draft.CreatedBy = in.ID, p.UserID
	if in.Send {
		if form, err = s.prepare(ctx, draft, form, s.opts.Pages); err != nil {
			return nil, err
		}
	}

	var created *Document
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		created, err = s.store(ctx, tx, p, draft, form, in.Send, m)
		return err
	})
	if errors.Is(err, ErrTaken) { // the same request has just added it, or the id is a foreign one: a 404
		return loadDocument(ctx, s.pool, p.OrgID, draft.ID)
	}
	if err != nil {
		return nil, err
	}
	return created, nil
}

// addDraft stores a new document with its first event. It gives false if the id is taken.
func (s *Service) addDraft(ctx context.Context, tx pgx.Tx, p authz.Principal, draft *Document, m Meta) (bool, error) {
	now := s.opts.Now()
	added, err := insertDocument(ctx, tx, draft, now)
	if err != nil || !added {
		return false, err
	}
	if err := insertSigners(ctx, tx, draft.ID, draft.Signers); err != nil {
		return false, err
	}
	who, err := loadActor(ctx, tx, p)
	if err != nil {
		return false, err
	}
	if err := draft.record(ctx, tx, entry{Type: EventDocumentCreated, At: now, Actor: who, Meta: m}); err != nil {
		return false, err
	}
	_, err = announce(ctx, tx, draft, channels{})
	return true, err
}

// UpdateDraft replaces everything in a draft, the signers too: they get new ids. Before is the draft
// that the input was made from: if somebody has changed it since then, that change is not lost, and the
// error is errDraftChanged. It ignores in.ID and in.Send. The journal says nothing about it, because
// nobody has seen the draft yet.
func (s *Service) UpdateDraft(ctx context.Context, p authz.Principal, before *Document, in CreateInput) (*Document, error) {
	if err := checkState(before.Status, DocumentDraft); err != nil { // else a sent one can say that its template is gone
		return nil, err
	}
	// A draft that was filled in advance has a form of its own beside the template. It stays while the template does.
	templateID := ""
	if in.Form == nil && in.TemplateID != "" && in.TemplateID == before.TemplateID && before.Form != nil {
		templateID, in.TemplateID, in.Form = in.TemplateID, "", before.Form
	}
	draft, _, err := s.newDraft(ctx, p.OrgID, in)
	if err != nil {
		return nil, err
	}
	draft.TemplateID = cmp.Or(templateID, draft.TemplateID)

	var updated *Document
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		stored, err := lockDocument(ctx, tx, p.OrgID, before.ID)
		if err != nil {
			return err
		}
		if err := checkState(stored.Status, DocumentDraft); err != nil {
			return err
		}
		if !stored.UpdatedAt.Equal(before.UpdatedAt) {
			return errDraftChanged
		}
		draft.ID = stored.ID
		if err := updateDraft(ctx, tx, draft); err != nil {
			return err
		}
		if err := insertSigners(ctx, tx, draft.ID, draft.Signers); err != nil {
			return err
		}
		updated, err = loadDocument(ctx, tx, p.OrgID, draft.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// newDraft checks the input and makes a document of it that is not stored yet. The second result
// is its form, also if it comes from a template.
func (s *Service) newDraft(ctx context.Context, orgID string, in CreateInput) (*Document, docform.Form, error) {
	fail := func(err error) (*Document, docform.Form, error) { return nil, docform.Form{}, err }

	in.trim()
	if err := webutil.ValidateStruct(in); err != nil {
		return fail(fiber.NewError(fiber.StatusBadRequest, err.Error()))
	}
	if (in.TemplateID == "") == (in.Form == nil) {
		return fail(fiber.NewError(fiber.StatusBadRequest, "A document needs a template or a form, and not both"))
	}
	// A form of the document itself has the limits of the form of a template.
	if in.Form != nil {
		if problems := in.Form.CheckLimits(); len(problems) > 0 {
			return fail(fieldsInvalid("The document cannot be saved", docform.ByField(problems)))
		}
	}
	signers, err := newSigners(in.Signers)
	if err != nil {
		return fail(err)
	}
	if err := checkMetadata(in.Metadata); err != nil {
		return fail(err)
	}
	days, err := checkReminderDays(in.ReminderDays)
	if err != nil {
		return fail(err)
	}

	draft := &Document{
		OrganizationID: orgID, TemplateID: in.TemplateID, Form: in.Form, Message: in.Message, Locale: in.Locale,
		Status: DocumentDraft, ExpiresAt: in.ExpiresAt, ReminderDays: days, Signers: signers,
		ExternalID: in.ExternalID, Metadata: in.Metadata,
	}
	form, err := s.formOf(ctx, draft)
	if err != nil {
		return fail(err)
	}
	if len(in.Values) > 0 {
		filled, problems := form.Prefill(in.Values)
		if len(problems) > 0 {
			byKey := make(map[string]string, len(problems))
			for key, text := range problems {
				byKey[strings.TrimSuffix("values."+key, ".")] = text // an empty key is about all values
			}
			return fail(fieldsInvalid("The document cannot be saved", byKey))
		}
		form, draft.Form = filled, &filled
	}
	if draft.Title = cmp.Or(in.Title, strings.TrimSpace(form.Title)); draft.Title == "" {
		return fail(fiber.NewError(fiber.StatusBadRequest, "Title is required"))
	}
	return draft, form, nil
}

func (in *CreateInput) trim() {
	in.Signers = slices.Clone(in.Signers) // the list belongs to the caller
	texts := []*string{&in.Title, &in.Message, &in.Locale}
	for i := range in.Signers {
		signer := &in.Signers[i]
		texts = append(texts, &signer.Name, &signer.Email, &signer.Phone)
	}
	for _, text := range texts {
		*text = strings.TrimSpace(*text)
	}
}

// newSigners makes positions without gaps: 10, 20, 20 becomes 1, 2, 2.
func newSigners(inputs []SignerInput) ([]Signer, error) {
	var steps []int // the positions, each once
	roles := map[string]bool{}
	for _, in := range inputs {
		if roles[in.RoleID] {
			return nil, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Two signers have the role %q", in.RoleID))
		}
		roles[in.RoleID] = true
		steps = append(steps, in.Position)
	}
	slices.Sort(steps)
	steps = slices.Compact(steps)
	byList := len(steps) == 1 && steps[0] == 0
	if len(steps) > 0 && steps[0] < 1 && !byList {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Give every signer a position from 1, or none of them")
	}

	signers := make([]Signer, len(inputs))
	for i, in := range inputs {
		position := i
		if !byList {
			position, _ = slices.BinarySearch(steps, in.Position)
		}
		signers[i] = Signer{
			RoleID: in.RoleID, Position: position + 1, Name: in.Name, Email: in.Email, Phone: in.Phone,
			Status: SignerWaiting, Delivery: in.Delivery,
		}
	}
	return signers, nil
}

// formOf gives the form of a draft as it is now: its own or the one of its template. It uses a
// connection of the pool, so a transaction must not be open.
func (s *Service) formOf(ctx context.Context, draft *Document) (docform.Form, error) {
	if draft.Form != nil {
		return *draft.Form, nil
	}
	if draft.TemplateID == "" { // the row of the template is gone
		return docform.Form{}, errTemplateNotFound
	}
	template, err := (&queries.TemplateQueries{Pool: s.pool}).Template(ctx, draft.OrganizationID, draft.TemplateID)
	if err != nil {
		if errors.Is(notFound(err), errNotFound) {
			return docform.Form{}, errTemplateNotFound
		}
		return docform.Form{}, err
	}
	return template.Content, nil
}
