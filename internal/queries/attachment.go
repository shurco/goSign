package queries

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Attachments returns the files that a signer has attached, also those of a draft.
func (q *FileQueries) Attachments(ctx context.Context, orgID, signerID string) ([]File, error) {
	return q.files(ctx, `SELECT `+fileColumns+` FROM file WHERE organization_id = $1 AND signer_id = $2 AND kind = 'attachment'`, orgID, signerID)
}

// DeleteAttachments deletes the rows of all files that a signer has attached and returns them.
func (q *FileQueries) DeleteAttachments(ctx context.Context, orgID, signerID string) ([]File, error) {
	return q.files(ctx, `DELETE FROM file WHERE organization_id = $1 AND signer_id = $2 AND kind = 'attachment' RETURNING `+fileColumns, orgID, signerID)
}

// signedAttachments are the files that are a part of signed answers. A file of a signer who has not signed
// yet is a draft, and members see no drafts.
const signedAttachments = `
	SELECT ` + fileColumns + ` FROM file
	WHERE organization_id = $1 AND kind = 'attachment' AND EXISTS (
		SELECT 1 FROM signer s
		WHERE s.id = file.signer_id AND s.status = 'signed' AND s."values" -> file.field_id ->> 'file_id' = file.id::text
	)`

// SignedAttachment returns a file of the organization that a signer has signed with, pgx.ErrNoRows if the id
// is not such a file.
func (q *FileQueries) SignedAttachment(ctx context.Context, orgID, id string) (File, error) {
	return scanFile(q.q.QueryRow(ctx, signedAttachments+` AND id = $2`, orgID, id))
}

// DocumentAttachments returns the files that the signers of a document have signed with.
func (q *FileQueries) DocumentAttachments(ctx context.Context, orgID, documentID string) ([]File, error) {
	return q.files(ctx, signedAttachments+` AND signer_id IN (SELECT id FROM signer WHERE document_id = $2) ORDER BY created_at, id`, orgID, documentID)
}

func (q *FileQueries) files(ctx context.Context, query string, args ...any) ([]File, error) {
	rows, err := q.q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (File, error) { return scanFile(row) })
}
