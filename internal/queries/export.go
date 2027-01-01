package queries

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ExportFilter chooses the documents of an export. From and To are days of the creation, both
// included, in the time zone of the organization. An empty one is no limit.
type ExportFilter struct {
	From   string   `json:"from"` // YYYY-MM-DD
	To     string   `json:"to"`
	States []string `json:"states"`
}

// Export is a row of the table export with the size of its file.
type Export struct {
	ID          string
	RequestedBy string // empty for an API key
	Filter      ExportFilter
	State       string // expired also if nobody has stored that yet
	Done, Total int    // documents
	FileID      string // empty unless the archive can be downloaded
	Size        int64
	ExpiresAt   *time.Time
	Error       string // a code
	CreatedAt   time.Time
	FinishedAt  *time.Time
}

// ErrExportRunning means that the organization has an export that is not finished.
var ErrExportRunning = errors.New("queries: an export of the organization runs already")

// ExportQueries keeps the exports of organizations.
type ExportQueries struct {
	q Querier
}

// NewExportQueries creates export queries.
func NewExportQueries(q Querier) *ExportQueries {
	return &ExportQueries{q: q}
}

const exportSQL = `
	SELECT e.id::text, coalesce(e.requested_by::text, ''), e.filter,
		CASE WHEN e.state = 'ready' AND e.expires_at <= now() THEN 'expired' ELSE e.state END,
		e.done, e.total,
		CASE WHEN e.state = 'ready' AND e.expires_at > now() THEN e.file_id::text ELSE '' END,
		coalesce(f.size, 0), e.expires_at, e.error, e.created_at, e.finished_at
	FROM export e LEFT JOIN file f ON f.id = e.file_id
	WHERE e.organization_id = $1`

// Add stores a new export that waits for its turn. A taken id changes nothing.
func (q *ExportQueries) Add(ctx context.Context, orgID, id, requestedBy string, filter ExportFilter) error {
	_, err := q.q.Exec(ctx, `
		INSERT INTO export (id, organization_id, requested_by, filter) VALUES ($1, $2, NULLIF($3, '')::uuid, $4)
		ON CONFLICT (id) DO NOTHING
	`, id, orgID, requestedBy, filter)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "export_one_at_a_time" {
		return ErrExportRunning
	}
	return err
}

// Get returns an export of the organization, pgx.ErrNoRows if there is none.
func (q *ExportQueries) Get(ctx context.Context, orgID, id string) (Export, error) {
	rows, err := q.q.Query(ctx, exportSQL+` AND e.id = $2`, orgID, id)
	if err != nil {
		return Export{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Export])
}

// List returns all exports of the organization.
func (q *ExportQueries) List(ctx context.Context, orgID string) ([]Export, error) {
	rows, err := q.q.Query(ctx, exportSQL, orgID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Export])
}

// Start begins the work on an export, also again after a failure. It gives pgx.ErrNoRows if the
// export is deleted or finished.
func (q *ExportQueries) Start(ctx context.Context, orgID, id string, total int) error {
	return changeOne(ctx, q.q, `
		UPDATE export SET state = 'running', done = 0, total = $3 WHERE id = $2 AND organization_id = $1 AND state IN ('pending', 'running')
	`, orgID, id, total)
}

// Progress stores how many documents are in the archive. It gives pgx.ErrNoRows if nobody waits for it any more.
func (q *ExportQueries) Progress(ctx context.Context, orgID, id string, done int) error {
	return changeOne(ctx, q.q, `
		UPDATE export SET done = $3 WHERE id = $2 AND organization_id = $1 AND state = 'running'
	`, orgID, id, done)
}

// Finish gives a running export its file. It gives pgx.ErrNoRows if the export does not run.
func (q *ExportQueries) Finish(ctx context.Context, orgID, id, fileID string, kept time.Duration) error {
	return changeOne(ctx, q.q, `
		UPDATE export SET state = 'ready', done = total, file_id = $3, expires_at = now() + $4::interval, finished_at = now()
		WHERE id = $2 AND organization_id = $1 AND state = 'running'
	`, orgID, id, fileID, kept)
}

// Fail ends an export that has no file.
func (q *ExportQueries) Fail(ctx context.Context, orgID, id, reason string) error {
	_, err := q.q.Exec(ctx, `
		UPDATE export SET state = 'failed', error = $3, finished_at = now() WHERE id = $2 AND organization_id = $1 AND state IN ('pending', 'running')
	`, orgID, id, reason)
	return err
}

// FailStale ends the exports of all organizations that no job of this kind works on: the worker was killed in the
// last attempt, or could not write the failure.
func (q *ExportQueries) FailStale(ctx context.Context, jobKind, reason string) error {
	_, err := q.q.Exec(ctx, `
		UPDATE export e SET state = 'failed', error = $2, finished_at = now()
		WHERE e.state IN ('pending', 'running') AND NOT EXISTS (
			SELECT 1 FROM job WHERE kind = $1 AND payload->>'export_id' = e.id::text AND status IN ('queued', 'running'))
	`, jobKind, reason)
	return err
}

// Delete removes an export of the organization and returns the id of its file, empty without one.
func (q *ExportQueries) Delete(ctx context.Context, orgID, id string) (fileID string, err error) {
	err = q.q.QueryRow(ctx, `
		DELETE FROM export WHERE id = $2 AND organization_id = $1 RETURNING coalesce(file_id::text, '')
	`, orgID, id).Scan(&fileID)
	return fileID, err
}

// Ready counts the archives of the organization that can be downloaded, without the export with the id.
func (q *ExportQueries) Ready(ctx context.Context, orgID, exceptID string) (n int, err error) {
	err = q.q.QueryRow(ctx, `
		SELECT count(*) FROM export WHERE organization_id = $1 AND id <> $2 AND state = 'ready' AND expires_at > now()
	`, orgID, exceptID).Scan(&n)
	return n, err
}

// ExportFile names the file of an export.
type ExportFile struct{ OrgID, FileID string }

// Expired returns the files of the exports of all organizations that are too old.
func (q *ExportQueries) Expired(ctx context.Context) ([]ExportFile, error) {
	rows, err := q.q.Query(ctx, `
		SELECT organization_id::text, file_id::text FROM export WHERE state = 'ready' AND expires_at <= now()
	`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ExportFile])
}

// Expire takes the file from an export that is too old. It gives pgx.ErrNoRows if nothing has it any more.
func (q *ExportQueries) Expire(ctx context.Context, orgID, fileID string) error {
	return changeOne(ctx, q.q, `
		UPDATE export SET state = 'expired', file_id = NULL
		WHERE organization_id = $1 AND file_id = $2 AND state = 'ready' AND expires_at <= now()
	`, orgID, fileID)
}

// Owner returns the organization of the file if it is an archive that can still be downloaded, pgx.ErrNoRows
// else. It is only for a request with a signed address, like FileQueries.PublicPicture.
func (q *ExportQueries) Owner(ctx context.Context, fileID string) (orgID string, err error) {
	err = q.q.QueryRow(ctx, `
		SELECT organization_id::text FROM export WHERE file_id = $1 AND state = 'ready' AND expires_at > now()
	`, fileID).Scan(&orgID)
	return orgID, err
}

// Download returns the file of the organization if it is an archive that can still be downloaded, with
// the time when its export was asked for. pgx.ErrNoRows else.
func (q *ExportQueries) Download(ctx context.Context, orgID, fileID string) (File, time.Time, error) {
	var asked time.Time
	err := q.q.QueryRow(ctx, `
		SELECT created_at FROM export WHERE organization_id = $1 AND file_id = $2 AND state = 'ready' AND expires_at > now()
	`, orgID, fileID).Scan(&asked)
	if err != nil {
		return File{}, time.Time{}, err
	}
	f, err := NewFileQueries(q.q).File(ctx, orgID, fileID)
	return f, asked, err
}

// ExportDocument is a document that goes into an export.
type ExportDocument struct {
	ID    string
	Month string // YYYY/MM of the creation, in the time zone of the organization
}

// Documents returns the documents of the organization that the filter chooses, the oldest first.
func (q *ExportQueries) Documents(ctx context.Context, orgID string, f ExportFilter) ([]ExportDocument, error) {
	rows, err := q.q.Query(ctx, `
		SELECT d.id::text, to_char(d.created_at AT TIME ZONE o.timezone, 'YYYY/MM')
		FROM document d JOIN organization o ON o.id = d.organization_id
		WHERE d.organization_id = $1 AND d.status = ANY($2)
			AND d.created_at >= coalesce(NULLIF($3, '')::date::timestamp AT TIME ZONE o.timezone, '-infinity')
			AND d.created_at < coalesce((NULLIF($4, '')::date + 1)::timestamp AT TIME ZONE o.timezone, 'infinity')
		ORDER BY d.created_at, d.id
	`, orgID, f.States, f.From, f.To)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ExportDocument])
}

// ExportTemplate is a template that goes into an export.
type ExportTemplate struct {
	ID, Name string
	Content  []byte // the form, as JSON
}

// Form returns the form of a template of the organization, archived or not, as JSON.
func (q *ExportQueries) Form(ctx context.Context, orgID, templateID string) (content []byte, err error) {
	err = q.q.QueryRow(ctx, `
		SELECT content::text FROM template WHERE organization_id = $1 AND id = $2
	`, orgID, templateID).Scan(&content)
	return content, err
}

// Templates returns the templates of the organization that are not archived.
func (q *ExportQueries) Templates(ctx context.Context, orgID string) ([]ExportTemplate, error) {
	rows, err := q.q.Query(ctx, `
		SELECT id::text, name, content::text FROM template WHERE organization_id = $1 AND archived_at IS NULL ORDER BY created_at, id
	`, orgID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ExportTemplate])
}
