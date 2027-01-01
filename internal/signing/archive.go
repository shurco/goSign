package signing

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Archive is what an export keeps of a document, all of it read at one moment.
type Archive struct {
	Document *Document
	Values   map[string]any // the answers of those who have signed, by field id
	Events   []Event        // the journal, the oldest first
	Chain    ChainReport    // whether the journal still fits the document
}

// Archive reads a document of the organization for an export. A broken chain is a report and not an error:
// what is there still belongs to the organization.
func (s *Service) Archive(ctx context.Context, orgID, docID string) (*Archive, error) {
	var a Archive
	err := pgx.BeginTxFunc(ctx, s.pool, oneMoment, func(tx pgx.Tx) (err error) {
		if a.Document, err = loadDocument(ctx, tx, orgID, docID); err != nil {
			return err
		}
		c, err := loadChain(ctx, tx, orgID, docID)
		if err != nil {
			return err
		}
		a.Chain = c.verify()
		for _, e := range c.events {
			a.Events = append(a.Events, e.Event)
		}
		a.Values, err = loadOthers(ctx, tx, docID, "")
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("signing: read a document for an export: %w", err)
	}
	return &a, nil
}
