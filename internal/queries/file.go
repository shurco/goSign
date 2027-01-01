package queries

import (
	"context"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/models"
)

// File is a row of the table file. The bytes are in the storage that Backend names, see internal/files.
type File struct {
	ID, OrgID, Kind, ParentID, Backend, Key string
	SHA256                                  []byte
	Size                                    int64
	MIME                                    string
	Width, Height                           float64 // points of a page, pixels of a picture
	// SignerID, FieldID and Name are only those of a file that a signer has attached.
	SignerID, FieldID, Name string
	CreatedAt               time.Time
}

const fileColumns = `id, organization_id, kind, COALESCE(parent_id::text, ''), backend, storage_key, sha256, size, mime, width, height, COALESCE(signer_id::text, ''), field_id, name, created_at`

// scanFile reads a row with fileColumns.
func scanFile(row pgx.Row) (File, error) {
	var f File
	err := row.Scan(&f.ID, &f.OrgID, &f.Kind, &f.ParentID, &f.Backend, &f.Key, &f.SHA256, &f.Size, &f.MIME, &f.Width, &f.Height, &f.SignerID, &f.FieldID, &f.Name, &f.CreatedAt)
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
		INSERT INTO file (id, organization_id, kind, parent_id, backend, storage_key, sha256, size, mime, width, height, signer_id, field_id, name)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, '')::uuid, $13, $14)
	`, f.ID, orgID, f.Kind, f.ParentID, f.Backend, f.Key, f.SHA256, f.Size, f.MIME, f.Width, f.Height, f.SignerID, f.FieldID, f.Name)
	return err
}

// File returns a file of the organization, pgx.ErrNoRows if there is none.
func (q *FileQueries) File(ctx context.Context, orgID, id string) (File, error) {
	return scanFile(q.q.QueryRow(ctx, `SELECT `+fileColumns+` FROM file WHERE organization_id = $1 AND id = $2`, orgID, id))
}

// Pages returns those of the ids that are pages of the organization, by their id. An id can come from
// a client: one that is not a UUID in its usual form names no page.
func (q *FileQueries) Pages(ctx context.Context, orgID string, ids []string) (map[string]File, error) {
	rows, err := q.q.Query(ctx, `
		SELECT `+fileColumns+` FROM file WHERE organization_id = $1 AND id = ANY($2) AND kind = 'page'
	`, orgID, onlyUUIDs(ids))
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

// onlyUUIDs returns the ids that are UUIDs in their usual form: any other text fails a query.
func onlyUUIDs(ids []string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		parsed, err := uuid.Parse(id)
		return err != nil || parsed.String() != id
	})
}

// PageDocuments returns the pages of the organization among ids as the documents of a template, in
// the order of ids and each once. The addresses of the pictures are empty: files.Store.Address fills them.
func (q *FileQueries) PageDocuments(ctx context.Context, orgID string, ids []string) ([]models.Document, error) {
	rows, err := q.q.Query(ctx, `
		SELECT p.id, p.created_at, v.width, v.height
		FROM file p JOIN file v ON v.parent_id = p.id AND v.kind = 'preview'
		WHERE p.organization_id = $1 AND p.id = ANY($2) AND p.kind = 'page'
	`, orgID, onlyUUIDs(ids))
	if err != nil {
		return nil, err
	}
	found := map[string]models.Document{}
	var (
		id            string
		created       time.Time
		width, height float64
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &created, &width, &height}, func() error {
		found[id] = models.Document{
			ID: id, CreatedAt: created, Metadata: models.DocMetadata{Pdf: models.Pdf{NumberOfPages: 1}},
			// The name of the picture is the number of the page in its document, which the web app reads.
			PreviewImages: []models.PreviewImages{{ID: id, FileName: "0.jpg", Metadata: models.ImgMetadata{Width: int(width), Height: int(height)}}},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	documents := make([]models.Document, 0, len(found))
	for _, id := range ids {
		if document, ok := found[id]; ok {
			documents = append(documents, document)
			delete(found, id)
		}
	}
	return documents, nil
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
