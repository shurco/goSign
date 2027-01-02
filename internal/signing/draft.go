package signing

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var errTemplateNotFound = webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Template not found")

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

	signers, days, err := checkInput(&in)
	if err != nil {
		return fail(err)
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
		return fail(errNoTitle)
	}
	return draft, form, nil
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
