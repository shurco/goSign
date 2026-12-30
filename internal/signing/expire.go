package signing

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// clockSkew is how much too early the job for a deadline can come if the clock was set back.
const clockSkew = time.Minute

// Expire closes a document whose deadline has passed. Only the job for the deadline calls it, so
// it asks for no organization, and a document that is closed or gone is no error. If the deadline
// was moved, another job waits for the new one, and this one does nothing.
func (s *Service) Expire(ctx context.Context, docID string) error {
	err := s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		var orgID string
		if err := tx.QueryRow(ctx, `SELECT organization_id::text FROM document WHERE id = $1`, docID).Scan(&orgID); err != nil {
			return nil, notFound(err)
		}
		doc, err := lockDocument(ctx, tx, orgID, docID)
		if err != nil {
			return nil, err
		}
		now := s.opts.Now()
		switch {
		case doc.overdue(now):
			return doc, errExpired // change stores it
		case doc.overdue(now.Add(clockSkew)):
			return doc, errors.New("signing: the deadline of the document has not come yet") // the job runs again
		default:
			return doc, nil
		}
	})
	if errors.Is(err, errExpired) || errors.Is(err, errNotFound) {
		return nil
	}
	return err
}
