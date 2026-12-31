package queries

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// VerifiedDocument is what both routes of the verification tell about one of our documents. It has no
// title, no name and no address: who has the file reads the rest in it.
type VerifiedDocument struct {
	ID          string     `json:"id"`
	Status      string     `json:"status"`
	CompletedAt *time.Time `json:"completed_at"`
	SHA256      string     `json:"sha256"`      // of the finished file, empty while it is made
	Fingerprint string     `json:"fingerprint"` // of the certificate
}

// verifiedSQL reads VerifiedDocument. Nobody outside may learn that a draft exists.
const verifiedSQL = `
	SELECT d.id::text, d.status,
		CASE WHEN d.status = 'completed' THEN d.finished_at END,
		coalesce(encode(f.sha256, 'hex'), ''),
		coalesce((SELECT e.body->'data'->>'fingerprint' FROM document_event e
			WHERE e.document_id = d.id AND e.type = 'document.sealed' ORDER BY e.seq DESC LIMIT 1), '')
	FROM document d
	LEFT JOIN file f ON f.id = d.file_id AND f.kind = 'signed'
	WHERE d.status <> 'draft' AND `

// FinishedFile returns what anybody may know about a document. Its id is printed on the finished file.
// pgx.ErrNoRows means that there is none, or only a draft.
func (q *DocumentQueries) FinishedFile(ctx context.Context, docID string) (VerifiedDocument, error) {
	return q.verified(ctx, `d.id = $1`, docID)
}

// BySHA256 returns the document whose finished file has this hash, or pgx.ErrNoRows.
func (q *DocumentQueries) BySHA256(ctx context.Context, hash []byte) (VerifiedDocument, error) {
	return q.verified(ctx, `f.sha256 = $1`, hash)
}

func (q *DocumentQueries) verified(ctx context.Context, where string, arg any) (VerifiedDocument, error) {
	rows, err := q.Query(ctx, verifiedSQL+where, arg)
	if err != nil {
		return VerifiedDocument{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[VerifiedDocument])
}
