package queries

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier runs a statement. A pool and a transaction both fit.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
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

// JobStats shows whether the queue keeps up.
type JobStats struct {
	OldestOverdue time.Duration // how long the oldest due job waits, 0 if none does
	Dead          int
}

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
		WHERE status IN ('queued', 'running') AND run_at <= $2
			AND (status = 'queued' OR locked_until <= $2)
			AND kind <> ALL(coalesce($1::text[], '{}'))
	`, kinds, now).Scan(&other)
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

// JobStats returns the state of the queue. A job is overdue when it could run and nobody runs it.
func (q *JobQueries) JobStats(ctx context.Context, now time.Time) (JobStats, error) {
	var (
		stats JobStats
		due   *time.Time
	)
	err := q.q.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM job WHERE status = 'dead'),
			(SELECT min(CASE status WHEN 'queued' THEN run_at ELSE locked_until END) FROM job WHERE status IN ('queued', 'running'))
	`).Scan(&stats.Dead, &due)
	if due != nil {
		stats.OldestOverdue = max(0, now.Sub(*due))
	}
	return stats, err
}
