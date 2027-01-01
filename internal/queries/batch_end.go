package queries

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrBatchRunning means that the organization has a bulk send that is being sent.
var ErrBatchRunning = errors.New("queries: a bulk send of the organization runs already")

// Start makes a checked batch a running one and keeps who sends it, ErrBatchRunning while another one of
// the organization has not ended. The caller holds the lock of the batch.
func (q *BatchQueries) Start(ctx context.Context, orgID string, b Batch) error {
	_, err := q.q.Exec(ctx, `
		UPDATE batch SET state = 'running', started_by = NULLIF($3, '')::uuid, started_key_id = $4, started_ip = $5, started_agent = $6
		WHERE id = $1 AND organization_id = $2
	`, b.ID, orgID, b.StartedBy, b.StartedKeyID, b.StartedIP, b.StartedAgent)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "batch_one_running" {
		return ErrBatchRunning
	}
	return err
}

// Running returns the bulk send of the organization that is being sent, pgx.ErrNoRows if there is none.
func (q *BatchQueries) Running(ctx context.Context, orgID string) (id, fileName string, err error) {
	err = q.q.QueryRow(ctx, `
		SELECT id::text, file_name FROM batch WHERE organization_id = $1 AND state = 'running' AND ended_at IS NULL
	`, orgID).Scan(&id, &fileName)
	return id, fileName, err
}

// FailLost ends as failed the rows of running batches that no job of the kind will send: their last one has
// died without marking them. Without it such a batch runs for good and holds back the next one.
func (q *BatchQueries) FailLost(ctx context.Context, jobKind string, problem RowError) error {
	_, err := q.q.Exec(ctx, `
		UPDATE batch_row r SET state = 'failed', errors = $2
		FROM batch b
		WHERE b.id = r.batch_id AND b.state = 'running' AND r.state = 'ready' AND (r.batch_id::text, r.row_no::text) NOT IN (
			SELECT payload->>'batch_id', payload->>'row' FROM job WHERE kind = $1 AND status IN ('queued', 'running'))
	`, jobKind, []RowError{problem})
	return err
}

// End notes the end of the running batches that have no row left to send, of one organization or of all
// if orgID is empty.
func (q *BatchQueries) End(ctx context.Context, orgID string) error {
	_, err := q.q.Exec(ctx, `
		UPDATE batch b SET ended_at = now()
		WHERE state = 'running' AND ended_at IS NULL AND ($1 = '' OR organization_id = NULLIF($1, '')::uuid)
		  AND NOT EXISTS (SELECT 1 FROM batch_row WHERE batch_id = b.id AND state = 'ready')
	`, orgID)
	return err
}

// Erase removes the column names, the cells and the errors of the rows of every batch that ended longer
// ago than life, or was uploaded so long ago and never started.
func (q *BatchQueries) Erase(ctx context.Context, life time.Duration) error {
	// One statement, so a batch is not marked without its rows. A start that holds a batch is waited for,
	// and the batch is then running.
	_, err := q.q.Exec(ctx, `
		WITH due AS (
			UPDATE batch SET erased_at = now(), columns = '[]'
			WHERE erased_at IS NULL
			  AND (ended_at <= now() - $1::interval OR state IN ('draft', 'checked') AND created_at <= now() - $1::interval)
			RETURNING id
		)
		UPDATE batch_row r SET data = '[]', errors = '[]' FROM due WHERE r.batch_id = due.id
	`, life)
	return err
}
