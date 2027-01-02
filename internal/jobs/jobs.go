// Package jobs is the queue for work that must survive a restart: emails, webhooks, SMS, the expiry of
// documents and their finished PDFs.
//
// Enqueue writes a job to the database, in the transaction of the caller if there is one.
// The worker process runs it with the handler registered for its kind.
//
// A job runs at least once. If the process dies after the handler has sent an email and before
// the job is marked as done, the email is sent again. Job.ID is the same for all attempts, so
// a receiver can recognize the repetition.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/shurco/firmisto/internal/queries"
)

// Querier is where Enqueue writes: a pool or a transaction.
type Querier = queries.Querier

// Job is one attempt to run a job.
type Job = queries.Job

// Handler runs a job. An error means another attempt later, unless it is Permanent.
// The error text is stored in the database and logged: it must hold no secret and no response
// body of another server. The context ends after two minutes, for a kind of longKinds after its time,
// or when the worker stops.
type Handler func(ctx context.Context, j Job) error

var registered = map[string]Handler{}

// Register sets the handler for a kind of job. Call it before Run.
func Register(kind string, h Handler) {
	registered[kind] = h
}

// Enqueue adds a job that runs at runAt, or at once if runAt is zero. The payload is stored as
// JSON and must not hold tokens, passwords or other secrets.
//
// A payload may have the method DedupKey() string. While the queue remembers a job of this kind
// with the same key, finished or not, Enqueue adds nothing and gives no error. With the method
// DedupWindow() time.Duration this ends when the job is older than that: then the new job takes its
// place, unless the old one is running at this moment.
func Enqueue(ctx context.Context, q Querier, kind string, payload any, runAt time.Time) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("jobs: payload of %s: %w", kind, err)
	}
	var dedupKey string
	if p, ok := payload.(interface{ DedupKey() string }); ok {
		dedupKey = p.DedupKey()
	}
	var window time.Duration
	if p, ok := payload.(interface{ DedupWindow() time.Duration }); ok {
		window = p.DedupWindow()
	}
	if runAt.IsZero() {
		runAt = time.Now()
	}
	if err := queries.NewJobQueries(q).AddJob(ctx, kind, body, dedupKey, window, runAt); err != nil {
		return fmt.Errorf("jobs: enqueue %s: %w", kind, err)
	}
	return nil
}

type permanentError struct{ error }

func (e permanentError) Unwrap() error { return e.error }

// Permanent marks an error that another attempt cannot fix. The job ends at once.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanentError{err}
}

func isPermanent(err error) bool {
	_, ok := errors.AsType[permanentError](err)
	return ok
}

// IsFinal tells whether the job ends for good if this attempt gives the error.
func IsFinal(j Job, err error) bool {
	return j.Attempt >= maxAttempts || isPermanent(err)
}
