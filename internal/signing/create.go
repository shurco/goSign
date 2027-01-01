package signing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/queries"
)

// defaultLife is how long a new document can be signed if its sender says nothing about it.
const defaultLife = 30 * 24 * time.Hour

// DefaultDeadline is the deadline of a new document whose sender says nothing about it. Who makes a
// document for a sender asks here: Create takes no deadline as none.
func (s *Service) DefaultDeadline() time.Time { return s.opts.Now().Add(defaultLife) }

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
	draft, form, err := s.newDraft(ctx, p.OrgID, in) // asks the database nothing for an own form
	if err != nil {
		return nil, err
	}
	draft.ID, draft.CreatedBy = in.ID, p.UserID
	if in.Send { // the pages are not committed yet, so only tx sees them
		if form, err = s.prepare(ctx, draft, form, queries.NewFileQueries(tx).Pages); err != nil {
			return nil, err
		}
	}
	return s.store(ctx, tx, p, draft, form, in.Send, m)
}

// store adds a new draft and sends it if asked, and returns the document as it is then.
func (s *Service) store(ctx context.Context, tx pgx.Tx, p authz.Principal, draft *Document, form docform.Form, send bool, m Meta) (*Document, error) {
	added, err := s.addDraft(ctx, tx, p, draft, m)
	if err != nil {
		return nil, err
	}
	if send && added {
		stored, err := lockDocument(ctx, tx, p.OrgID, draft.ID)
		if err != nil {
			return nil, err
		}
		if err := s.send(ctx, tx, p, stored, form, m); err != nil {
			return nil, err
		}
	}
	// If it was not added, the same request has just added it, or the id is a foreign one.
	return loadDocument(ctx, tx, p.OrgID, draft.ID)
}
