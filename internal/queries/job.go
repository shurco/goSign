package queries

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier runs a statement. A pool and a transaction both fit.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Job is one attempt to run a job. ID is the same for all attempts, Attempt starts with 1.
type Job struct {
	ID      string
	Kind    string
	Payload json.RawMessage
	Attempt int

	lockedUntil time.Time // tells two owners with the same attempt number apart, see ReturnJob
}

// ErrJobNotDead means that a job waits, runs or is done, so there is nothing to repeat.
var ErrJobNotDead = errors.New("queries: the job is not dead")

// JobInfo is what the administrator of the server sees of a job. The payload stays inside: it has
// data of organizations.
type JobInfo struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Attempts   int        `json:"attempts"`
	LastError  string     `json:"last_error"`
	CreatedAt  time.Time  `json:"created_at"`
	RunAt      time.Time  `json:"run_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// overdueSQL is true for a job that could run at the time @now and that nobody runs.
const overdueSQL = `status IN ('queued', 'running') AND run_at <= @now AND (status = 'queued' OR locked_until <= @now)`

// jobLists are the lists of ListJobs: which jobs they have, and in which order. No other word is a list.
var jobLists = map[string]struct{ where, order string }{
	"dead":    {`status = 'dead'`, `finished_at DESC, id`},
	"overdue": {overdueSQL, `run_at, id`}, // also those of a kind that no worker knows
}

// JobLists are the names of the lists.
func JobLists() []string { return slices.Sorted(maps.Keys(jobLists)) }

// JobQueries keeps the queue of jobs. The jobs belong to the server, not to an organization.
//
// The caller gives the time, and a row holds times of several machines: the API that added the job
// and the workers that took it. Their clocks must agree. A worker whose clock is ahead by more than
// the lease minus the time limit of a handler (three minutes in internal/jobs) takes a job that
// another one still runs.
type JobQueries struct {
	q Querier
}

// NewJobQueries creates job queries.
func NewJobQueries(q Querier) *JobQueries {
	return &JobQueries{q: q}
}

// AddJob puts a job into the queue. A second job with the same kind and dedupKey is skipped
// without an error. An empty dedupKey turns this off. With a window the second one replaces the
// first if that is older than the window and not running. It gets an id of its own.
//
// While the first one runs, the second one is dropped whatever the window says: the attempt that runs
// does the work. If just this attempt fails for good, for example because the mail server refuses the
// recipient, nothing is left of the wish and the person has to ask again.
func (q *JobQueries) AddJob(ctx context.Context, kind string, payload []byte, dedupKey string, window time.Duration, runAt time.Time) error {
	_, err := q.q.Exec(ctx, `
		INSERT INTO job (kind, payload, dedup_key, run_at)
		VALUES ($1, $2, NULLIF($3, ''), $4)
		ON CONFLICT (kind, dedup_key) WHERE dedup_key IS NOT NULL DO UPDATE
		SET id = DEFAULT, payload = EXCLUDED.payload, status = 'queued', attempts = 0, run_at = EXCLUDED.run_at,
			last_error = NULL, created_at = now(), finished_at = NULL
		WHERE $5::interval > '0' AND job.created_at <= now() - $5::interval AND job.status <> 'running'
	`, kind, payload, dedupKey, runAt, window)
	return err
}

// ClaimJob takes the job that waits longest, or one whose worker did not finish in time, and
// counts the attempt. It gives pgx.ErrNoRows when no job of these kinds is due.
func (q *JobQueries) ClaimJob(ctx context.Context, kinds []string, maxAttempts int, now, lockedUntil time.Time) (Job, error) {
	var job Job
	err := q.q.QueryRow(ctx, `
		UPDATE job SET status = 'running', attempts = attempts + 1, locked_until = $4
		WHERE id = (
			SELECT id FROM job
			WHERE status IN ('queued', 'running') AND run_at <= $3
				AND (status = 'queued' OR locked_until <= $3)
				AND kind = ANY($1) AND attempts < $2
			ORDER BY run_at
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING id, kind, payload, attempts, locked_until
	`, kinds, maxAttempts, now, lockedUntil).Scan(&job.ID, &job.Kind, &job.Payload, &job.Attempt, &job.lockedUntil)
	return job, err
}

// RenewJob moves the end of the lease of a running job. It gives pgx.ErrNoRows when another worker has
// taken the job.
func (q *JobQueries) RenewJob(ctx context.Context, job *Job, lockedUntil time.Time) error {
	return q.q.QueryRow(ctx, `
		UPDATE job SET locked_until = $4 WHERE id = $1 AND attempts = $2 AND locked_until = $3 AND status = 'running'
		RETURNING locked_until
	`, job.ID, job.Attempt, job.lockedUntil, lockedUntil).Scan(&job.lockedUntil)
}

// FinishJob marks the job as done. Like the other results of an attempt, it gives pgx.ErrNoRows
// and changes nothing when the attempt has already ended or another worker has taken the job.
// So the caller can repeat it after an error.
func (q *JobQueries) FinishJob(ctx context.Context, job Job, now time.Time) error {
	return q.endAttempt(ctx, job, `status = 'done', finished_at = $4`, now)
}

// RetryJob puts the job back until the next attempt.
func (q *JobQueries) RetryJob(ctx context.Context, job Job, runAt time.Time, lastError string) error {
	return q.endAttempt(ctx, job, `status = 'queued', run_at = $4, last_error = $5`, runAt, lastError)
}

// KillJob ends the job without another attempt.
func (q *JobQueries) KillJob(ctx context.Context, job Job, now time.Time, lastError string) error {
	return q.endAttempt(ctx, job, `status = 'dead', finished_at = $4, last_error = $5`, now, lastError)
}

// ReturnJob puts the job back as if this attempt had not been made.
func (q *JobQueries) ReturnJob(ctx context.Context, job Job) error {
	return q.endAttempt(ctx, job, `status = 'queued', attempts = attempts - 1`)
}

func (q *JobQueries) endAttempt(ctx context.Context, job Job, set string, args ...any) error {
	return changeOne(ctx, q.q,
		`UPDATE job SET locked_until = NULL, `+set+` WHERE id = $1 AND attempts = $2 AND locked_until = $3 AND status = 'running'`,
		append([]any{job.ID, job.Attempt, job.lockedUntil}, args...)...)
}

// KillLostJobs ends the jobs whose worker disappeared during the last attempt, and counts them.
func (q *JobQueries) KillLostJobs(ctx context.Context, maxAttempts int, now time.Time) (int64, error) {
	tag, err := q.q.Exec(ctx, `
		UPDATE job SET status = 'dead', finished_at = $2, locked_until = NULL,
			last_error = 'the worker stopped during the last attempt'
		WHERE status = 'running' AND locked_until <= $2 AND attempts >= $1
	`, maxAttempts, now)
	return tag.RowsAffected(), err
}

// OverdueKindsExcept returns the other kinds that have a job which could run and does not.
func (q *JobQueries) OverdueKindsExcept(ctx context.Context, kinds []string, now time.Time) ([]string, error) {
	var other []string
	err := q.q.QueryRow(ctx, `
		SELECT array_agg(DISTINCT kind ORDER BY kind) FROM job
		WHERE `+overdueSQL+` AND kind <> ALL(coalesce(@kinds::text[], '{}'))
	`, pgx.NamedArgs{"now": now, "kinds": kinds}).Scan(&other)
	return other, err
}

// DeleteFinishedJobs forgets done and dead jobs that finished before the given times.
func (q *JobQueries) DeleteFinishedJobs(ctx context.Context, doneBefore, deadBefore time.Time) error {
	_, err := q.q.Exec(ctx, `
		DELETE FROM job
		WHERE (status = 'done' AND finished_at < $1) OR (status = 'dead' AND finished_at < $2)
	`, doneBefore, deadBefore)
	return err
}

// OldestOverdue tells how long the oldest job waits that could run and that nobody runs, 0 if there
// is none.
func (q *JobQueries) OldestOverdue(ctx context.Context, now time.Time) (time.Duration, error) {
	var due *time.Time
	err := q.q.QueryRow(ctx, `
		SELECT min(CASE status WHEN 'queued' THEN run_at ELSE locked_until END) FROM job WHERE status IN ('queued', 'running')
	`).Scan(&due)
	if due == nil {
		return 0, err
	}
	return max(0, now.Sub(*due)), err
}

// ListJobs returns a page of a list of JobLists, and how many jobs the whole list has.
func (q *JobQueries) ListJobs(ctx context.Context, list string, now time.Time, limit, offset int) (jobs []JobInfo, total int, err error) {
	choice, ok := jobLists[list]
	if !ok {
		return nil, 0, fmt.Errorf("queries: there is no list of jobs %q", list)
	}
	args := pgx.NamedArgs{"now": now, "limit": limit, "offset": offset}
	if err := q.q.QueryRow(ctx, `SELECT count(*) FROM job WHERE `+choice.where, args).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.q.Query(ctx, `
		SELECT id, kind, status, attempts, COALESCE(last_error, ''), created_at, run_at, finished_at
		FROM job WHERE `+choice.where+` ORDER BY `+choice.order+` LIMIT @limit OFFSET @offset
	`, args)
	if err != nil {
		return nil, 0, err
	}
	jobs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[JobInfo])
	return jobs, total, err
}

// ReviveJob puts a dead job back as if it had never run. The id stays, so a receiver recognizes the
// repetition. It gives pgx.ErrNoRows if there is no such job, and ErrJobNotDead: of two requests at
// once only one puts the job back.
func (q *JobQueries) ReviveJob(ctx context.Context, id string, now time.Time) error {
	err := changeOne(ctx, q.q, `
		UPDATE job SET status = 'queued', attempts = 0, run_at = $2, finished_at = NULL WHERE id = $1 AND status = 'dead'
	`, id, now)
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var exists bool
	if err := q.q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM job WHERE id = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrJobNotDead
	}
	return pgx.ErrNoRows
}
