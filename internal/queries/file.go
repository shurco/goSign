package queries

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// File is a row of the table file. The bytes are in the storage that Backend names, see internal/files.
type File struct {
	ID, OrgID, Kind, ParentID, Backend, Key string
	SHA256                                  []byte
	Size                                    int64
	MIME                                    string
	Width, Height                           float64 // points of a page, pixels of a picture
	CreatedAt                               time.Time
}

const fileColumns = `id, organization_id, kind, COALESCE(parent_id::text, ''), backend, storage_key, sha256, size, mime, width, height, created_at`

// scanFile reads a row with fileColumns.
func scanFile(row pgx.Row) (File, error) {
	var f File
	err := row.Scan(&f.ID, &f.OrgID, &f.Kind, &f.ParentID, &f.Backend, &f.Key, &f.SHA256, &f.Size, &f.MIME, &f.Width, &f.Height, &f.CreatedAt)
	return f, err
}

// FileQueries keeps the rows of the files of organizations.
type FileQueries struct {
	q Querier
}

// NewFileQueries creates file queries.
func NewFileQueries(q Querier) *FileQueries {
	return &FileQueries{q: q}
}

// AddFile adds the row of a file to the organization.
func (q *FileQueries) AddFile(ctx context.Context, orgID string, f File) error {
	_, err := q.q.Exec(ctx, `
		INSERT INTO file (id, organization_id, kind, parent_id, backend, storage_key, sha256, size, mime, width, height)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6, $7, $8, $9, $10, $11)
	`, f.ID, orgID, f.Kind, f.ParentID, f.Backend, f.Key, f.SHA256, f.Size, f.MIME, f.Width, f.Height)
	return err
}

// File returns a file of the organization, pgx.ErrNoRows if there is none.
func (q *FileQueries) File(ctx context.Context, orgID, id string) (File, error) {
	return scanFile(q.q.QueryRow(ctx, `SELECT `+fileColumns+` FROM file WHERE organization_id = $1 AND id = $2`, orgID, id))
}

// Pages returns those of the ids that are pages of the organization, by their id.
func (q *FileQueries) Pages(ctx context.Context, orgID string, ids []string) (map[string]File, error) {
	rows, err := q.q.Query(ctx, `
		SELECT `+fileColumns+` FROM file WHERE organization_id = $1 AND id = ANY($2) AND kind = 'page'
	`, orgID, ids)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (File, error) { return scanFile(row) })
	if err != nil {
		return nil, err
	}
	pages := make(map[string]File, len(found))
	for _, f := range found {
		pages[f.ID] = f
	}
	return pages, nil
}

// childOf picks the newest file of the kind that belongs to the file $1.
const childOf = `SELECT ` + fileColumns + ` FROM file WHERE parent_id = $1 AND kind = $2`

const newest = ` ORDER BY created_at DESC, id LIMIT 1`

// Child returns the file of the kind that belongs to a file of the organization, for example the
// thumbnail of a page. pgx.ErrNoRows if there is none.
func (q *FileQueries) Child(ctx context.Context, orgID, parentID, kind string) (File, error) {
	return scanFile(q.q.QueryRow(ctx, childOf+` AND organization_id = $3`+newest, parentID, kind, orgID))
}

// PublicPicture is Child without an organization. It is only for a request with a signed address:
// the signature is the proof that the server has given this picture to the sender.
func (q *FileQueries) PublicPicture(ctx context.Context, pageID, kind string) (File, error) {
	return scanFile(q.q.QueryRow(ctx, childOf+newest, pageID, kind))
}

// DeleteFile deletes the row of a file of the organization, with those of its pictures, and returns
// it. pgx.ErrNoRows if there is none.
func (q *FileQueries) DeleteFile(ctx context.Context, orgID, id string) (File, error) {
	return scanFile(q.q.QueryRow(ctx, `DELETE FROM file WHERE organization_id = $1 AND id = $2 RETURNING `+fileColumns, orgID, id))
}
