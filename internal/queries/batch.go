package queries

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/docform"
)

// States of a batch as it is stored. A running batch without a ready row has sent all it can.
const (
	BatchDraft     = "draft" // the columns are not chosen yet
	BatchChecked   = "checked"
	BatchRunning   = "running"
	BatchCancelled = "cancelled"
)

// States of a row of a batch.
const (
	RowNew       = "new"
	RowReady     = "ready" // checked, and not sent yet
	RowInvalid   = "invalid"
	RowSent      = "sent"
	RowFailed    = "failed"
	RowCancelled = "cancelled"
)

// Batch is a CSV file that is sent with a template.
type Batch struct {
	ID             string
	OrganizationID string
	TemplateID     string // empty if the template is gone
	TemplateName   string
	FileName       string
	Delimiter      string
	Columns        []string
	Mapping        map[string]int
	Options        BatchOptions
	Form           *docform.Form // nil until the rows are checked
	State          string
	Total          int
	StartedBy      string
	StartedKeyID   string
	StartedIP      string
	StartedAgent   string
	CreatedAt      time.Time
	ErasedAt       *time.Time     // when the columns and the data of the rows were erased
	Counts         map[string]int // rows by state
	Sample         []string       // the cells of the first row
}

// BatchOptions are the same for every document of a batch.
type BatchOptions struct {
	Message   string     `json:"message,omitzero"`
	Locale    string     `json:"locale,omitzero"`     // of the organization if empty
	ExpiresAt *time.Time `json:"expires_at,omitzero"` // the deadline of the organization if absent
	// ReminderDays are the days after an invitation for a reminder, [] for none and those of the
	// organization if absent.
	ReminderDays []int `json:"reminder_days,omitzero"`
}

// BatchRow is a row of the file.
type BatchRow struct {
	No         int
	Cells      []string
	State      string
	DocumentID string
	Errors     []RowError
}

// RowError is what is wrong with a row. Target is a key of the mapping, empty if it is about the whole row.
type RowError struct {
	Target  string `json:"target,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// BatchQueries read and write batches.
type BatchQueries struct{ q Querier }

// NewBatchQueries creates the queries.
func NewBatchQueries(q Querier) *BatchQueries { return &BatchQueries{q: q} }

// batchSelect is the columns of scanBatch. heavy are those of the file and of its check: the columns, the
// mapping, the form and the first row, which can be large.
func batchSelect(heavy [4]string) string {
	return `b.id::text, b.organization_id::text, coalesce(b.template_id::text, ''), coalesce(t.name, ''),
	b.file_name, b.delimiter, ` + heavy[0] + `, ` + heavy[1] + `, b.options, ` + heavy[2] + `, b.state, b.total,
	coalesce(b.started_by::text, ''), b.started_key_id, b.started_ip, b.started_agent, b.created_at, b.erased_at,
	(SELECT coalesce(json_object_agg(state, n), '{}') FROM (SELECT state, count(*) AS n FROM batch_row WHERE batch_id = b.id GROUP BY state) s),
	` + heavy[3]
}

var (
	batchColumns = batchSelect([4]string{"b.columns", "b.mapping", "b.form",
		"(SELECT data FROM batch_row WHERE batch_id = b.id ORDER BY row_no LIMIT 1)"})
	// listColumns are for the list, which answers with none of the heavy ones.
	listColumns = batchSelect([4]string{"NULL::text[]", "NULL::jsonb", "NULL::jsonb", "NULL::jsonb"})
)

const batchFrom = ` FROM batch b LEFT JOIN template t ON t.id = b.template_id AND t.organization_id = b.organization_id`

func scanBatch(row pgx.CollectableRow) (b Batch, err error) {
	err = row.Scan(&b.ID, &b.OrganizationID, &b.TemplateID, &b.TemplateName, &b.FileName, &b.Delimiter, &b.Columns,
		&b.Mapping, &b.Options, &b.Form, &b.State, &b.Total, &b.StartedBy, &b.StartedKeyID, &b.StartedIP, &b.StartedAgent,
		&b.CreatedAt, &b.ErasedAt, &b.Counts, &b.Sample)
	return b, err
}

// Batch returns a batch of the organization, pgx.ErrNoRows if it has no such batch.
func (q *BatchQueries) Batch(ctx context.Context, orgID, id string) (Batch, error) {
	rows, err := q.q.Query(ctx, `SELECT `+batchColumns+batchFrom+` WHERE b.id = $1 AND b.organization_id = $2`, id, orgID)
	if err != nil {
		return Batch{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanBatch)
}

// Batches returns a part of the batches of the organization, the newest first, and the cursor of the next part.
// They have no Columns, Mapping, Form and Sample.
func (q *BatchQueries) Batches(ctx context.Context, orgID string, after Cursor, limit int) ([]Batch, string, error) {
	rows, err := q.q.Query(ctx, `SELECT `+listColumns+batchFrom+`
		WHERE b.organization_id = $1 AND b.created_at <= $2 AND (b.created_at < $2 OR b.id > $3)
		ORDER BY b.created_at DESC, b.id LIMIT $4
	`, orgID, after.At, after.ID, limit+1)
	if err != nil {
		return nil, "", err
	}
	batches, err := pgx.CollectRows(rows, scanBatch)
	if err != nil {
		return nil, "", err
	}
	page, next := cut(batches, limit, func(b Batch) Cursor { return Cursor{At: b.CreatedAt, ID: b.ID} })
	return page, next, nil
}

// Insert stores a batch with its rows. It stores nothing if the id is taken. Use it in a transaction.
func (q *BatchQueries) Insert(ctx context.Context, orgID string, b Batch, createdBy string, rows []BatchRow) error {
	tag, err := q.q.Exec(ctx, `
		INSERT INTO batch (id, organization_id, template_id, created_by, file_name, delimiter, columns, total)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6, $7, $8)
		ON CONFLICT (id) DO NOTHING
	`, b.ID, orgID, b.TemplateID, createdBy, b.FileName, b.Delimiter, b.Columns, b.Total)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	numbers, data := make([]int, len(rows)), make([][]string, len(rows))
	for i, row := range rows {
		numbers[i], data[i] = row.No, row.Cells
	}
	// jsonb_array_elements and not unnest, which would flatten the lists of cells.
	_, err = q.q.Exec(ctx, `
		INSERT INTO batch_row (batch_id, row_no, data)
		SELECT $1::uuid, n.no::int, d.data
		FROM jsonb_array_elements_text($2::jsonb) WITH ORDINALITY n (no, i)
		JOIN jsonb_array_elements($3::jsonb) WITH ORDINALITY d (data, i) USING (i)
	`, b.ID, numbers, data)
	return err
}

// Lock returns the state of a batch of the organization and holds it until the end of the transaction.
// With exclusive nobody else holds it, else only those who hold it so too.
func (q *BatchQueries) Lock(ctx context.Context, orgID, id string, exclusive bool) (state string, err error) {
	strength := "SHARE"
	if exclusive {
		strength = "UPDATE"
	}
	err = q.q.QueryRow(ctx, `SELECT state FROM batch WHERE id = $1 AND organization_id = $2 FOR `+strength, id, orgID).Scan(&state)
	return state, err
}

// Rows returns the rows of a batch of the organization after the row, at most limit, and only those of
// the state if it is not empty.
func (q *BatchQueries) Rows(ctx context.Context, orgID, batchID, state string, after, limit int) ([]BatchRow, error) {
	rows, err := q.q.Query(ctx, `
		SELECT r.row_no, r.data, r.state, r.document_id::text, r.errors
		FROM batch_row r JOIN batch b ON b.id = r.batch_id
		WHERE b.id = $1 AND b.organization_id = $2 AND ($3 = '' OR r.state = $3) AND r.row_no > $4
		ORDER BY r.row_no LIMIT $5
	`, batchID, orgID, state, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[BatchRow])
}

// SaveCheck stores how the columns are used and what has come out of the check of the rows. The caller
// holds the lock of the batch.
func (q *BatchQueries) SaveCheck(ctx context.Context, orgID string, b Batch, rows []BatchRow) error {
	_, err := q.q.Exec(ctx, `
		UPDATE batch SET mapping = $3, options = $4, form = $5, state = 'checked' WHERE id = $1 AND organization_id = $2
	`, b.ID, orgID, b.Mapping, b.Options, b.Form)
	if err != nil {
		return err
	}
	type checked struct {
		No     int        `json:"no"`
		State  string     `json:"state"`
		Errors []RowError `json:"errors"`
	}
	list := make([]checked, len(rows))
	for i, row := range rows {
		list[i] = checked{row.No, row.State, append([]RowError{}, row.Errors...)}
	}
	_, err = q.q.Exec(ctx, `
		UPDATE batch_row r SET state = c.state, errors = c.errors
		FROM jsonb_to_recordset($3::jsonb) c (no int, state text, errors jsonb)
		WHERE r.batch_id = $1 AND r.row_no = c.no
		  AND EXISTS (SELECT 1 FROM batch WHERE id = $1 AND organization_id = $2)
	`, b.ID, orgID, list)
	return err
}

// Cancel stops a batch: the rows that have not gone are cancelled. The caller holds the lock of the batch.
func (q *BatchQueries) Cancel(ctx context.Context, orgID, batchID string) error {
	if err := changeOne(ctx, q.q, `UPDATE batch SET state = 'cancelled', ended_at = now() WHERE id = $1 AND organization_id = $2`, batchID, orgID); err != nil {
		return err
	}
	_, err := q.q.Exec(ctx, `UPDATE batch_row SET state = 'cancelled' WHERE batch_id = $1 AND state IN ('new', 'ready')`, batchID)
	return err
}

// LockRow returns a row of a batch of the organization and holds it until the end of the transaction.
func (q *BatchQueries) LockRow(ctx context.Context, orgID, batchID string, rowNo int) (BatchRow, error) {
	rows, err := q.q.Query(ctx, `
		SELECT r.row_no, r.data, r.state, r.document_id::text, r.errors
		FROM batch_row r JOIN batch b ON b.id = r.batch_id
		WHERE r.batch_id = $1 AND r.row_no = $2 AND b.organization_id = $3 FOR UPDATE OF r
	`, batchID, rowNo, orgID)
	if err != nil {
		return BatchRow{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[BatchRow])
}

// FinishRow ends a ready row as sent or failed. A row in another state stays.
func (q *BatchQueries) FinishRow(ctx context.Context, orgID, batchID string, rowNo int, state string, problems []RowError) error {
	_, err := q.q.Exec(ctx, `
		UPDATE batch_row SET state = $3, errors = $4 WHERE batch_id = $1 AND row_no = $2 AND state = 'ready'
		  AND EXISTS (SELECT 1 FROM batch WHERE id = $1 AND organization_id = $5)
	`, batchID, rowNo, state, append([]RowError{}, problems...), orgID)
	return err
}
