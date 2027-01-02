package signing

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/queries"
)

// Find is Document for an id that may be free: the result is nil then.
func (s *Service) Find(ctx context.Context, orgID, docID string) (*Document, error) {
	return findDocument(ctx, s.pool, orgID, docID)
}

// Reserve lets no other transaction make the document with this id until tx ends, and returns the
// document if it is there already.
func (s *Service) Reserve(ctx context.Context, tx pgx.Tx, orgID, docID string) (*Document, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, orgID+docID); err != nil {
		return nil, fmt.Errorf("signing: reserve a document: %w", err)
	}
	return findDocument(ctx, tx, orgID, docID)
}

func findDocument(ctx context.Context, q queries.Querier, orgID, docID string) (*Document, error) {
	d, err := loadDocument(ctx, q, orgID, docID)
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	return d, err
}

// CreateIn is Create in the transaction that stores the pages of the document. in has its own Form and
// an ID that Reserve has just found free.
func (s *Service) CreateIn(ctx context.Context, tx pgx.Tx, p authz.Principal, in CreateInput, m Meta) (*Document, error) {
	if err := s.applyDefaults(ctx, tx, p.OrgID, &in); err != nil {
		return nil, err
	}
	draft, form, err := s.newDraft(ctx, p.OrgID, in) // asks the database nothing for an own form
	if err != nil {
		return nil, err
	}
	draft.ID, draft.CreatedBy, draft.TemplateID = in.ID, p.UserID, in.CopiedFrom
	if in.Send { // the pages are not committed yet, so only tx sees them
		if form, err = s.prepare(ctx, draft, form, queries.NewFileQueries(tx).Pages); err != nil {
			return nil, err
		}
	}
	return s.store(ctx, tx, p, draft, form, in.Send, m)
}

// ErrTaken means that a document with this id was made meanwhile, or that the id is a foreign one. What
// the transaction has stored for the new document belongs to nothing, so it has to be rolled back.
var ErrTaken = errors.New("signing: the id of the document is taken")

// store adds a new draft and sends it if asked, and returns the document as it is then.
func (s *Service) store(ctx context.Context, tx pgx.Tx, p authz.Principal, draft *Document, form docform.Form, send bool, m Meta) (*Document, error) {
	added, err := s.addDraft(ctx, tx, p, draft, m)
	if err != nil {
		return nil, err
	}
	if !added {
		return nil, ErrTaken
	}
	if send {
		stored, err := lockDocument(ctx, tx, p.OrgID, draft.ID)
		if err != nil {
			return nil, err
		}
		if err := s.send(ctx, tx, p, stored, form, m); err != nil {
			return nil, err
		}
	}
	return loadDocument(ctx, tx, p.OrgID, draft.ID)
}

// Checker gives a function that tells what would stop a document from being made and sent, without
// making it. It is for many documents of one own form: it reads the pages once.
func (s *Service) Checker(orgID string) func(context.Context, CreateInput) ([]docform.Problem, error) {
	var pages map[string]queries.File
	read := func(ctx context.Context, orgID string, ids []string) (found map[string]queries.File, err error) {
		if pages == nil {
			pages, err = s.opts.Pages(ctx, orgID, ids)
		}
		return pages, err
	}
	return func(ctx context.Context, in CreateInput) ([]docform.Problem, error) {
		draft, form, err := s.newDraft(ctx, orgID, in)
		if err != nil {
			return nil, err
		}
		problems := s.problems(draft, form)
		pageProblems, err := checkPages(ctx, orgID, &form, read)
		return append(problems, pageProblems...), err
	}
}
