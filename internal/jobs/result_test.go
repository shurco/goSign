package jobs

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/logging"
)

// failingExec is a database that takes jobs, but fails to save results while fail returns true.
type failingExec struct {
	Querier
	fail func() bool
}

func (q failingExec) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if q.fail() {
		return pgconn.CommandTag{}, errors.New("the database system is shutting down")
	}
	return q.Querier.Exec(ctx, sql, args...)
}

// captureLog collects the log of one test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	logger, prev := zerolog.New(&out), logging.Log
	logging.Log = &logging.Logger{Logger: &logger}
	t.Cleanup(func() { logging.Log = prev })
	return &out
}

// The email has gone out. A short failure of the database must not send it again.
func TestWorker_SaveRepeated(t *testing.T) {
	for _, tt := range []struct {
		name   string
		result error
		status string
		logged int
	}{
		{"done", nil, "done", 0},
		{"failed", errors.New("connection refused"), "queued", 1},
		{"failed for good", Permanent(errors.New("no such mailbox")), "dead", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool, c, log := testutil.NewTestDB(t), newClock(), captureLog(t)
			w := newTestWorker(pool, c, func(context.Context, Job) error { return tt.result })
			w.savePause = 0
			failures := 3
			w.queries = queries.NewJobQueries(failingExec{pool, func() bool { failures--; return failures >= 0 }})
			enqueue(t, pool, testKind, nil, c.now())

			mustRunNext(t, w)

			assertStatus(t, onlyJob(t, pool), tt.status, 1)
			if got := strings.Count(log.String(), "A job failed"); got != tt.logged {
				t.Errorf("the failure is logged %d times, want %d:\n%s", got, tt.logged, log)
			}
			if got := strings.Count(log.String(), "cannot be saved yet"); got != 1 {
				t.Errorf("three failed tries to save are logged %d times, want once:\n%s", got, log)
			}
		})
	}
}

// Saving stops when another worker may take the job, or when the process has no time left.
func TestWorker_SaveGivesUp(t *testing.T) {
	for _, tt := range []struct {
		name string
		end  func(c *clock, abort func())
	}{
		{"the lease ends", func(c *clock, _ func()) { c.advance(lease) }},
		{"the worker stops", func(_ *clock, abort func()) { abort() }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool, c, log := testutil.NewTestDB(t), newClock(), captureLog(t)
			w := newTestWorker(pool, c, func(context.Context, Job) error { return nil })
			w.savePause, w.saveTimeout = 0, 0
			work, abort := context.WithCancel(t.Context())
			defer abort()
			tries := 0
			w.queries = queries.NewJobQueries(failingExec{pool, func() bool {
				if tries++; tries == 3 {
					tt.end(c, abort)
				}
				return true
			}})
			enqueue(t, pool, testKind, nil, c.now())

			returned := make(chan struct{})
			go func() {
				w.runNext(work)
				close(returned)
			}()
			receive(t, returned, "the worker to give up")

			if tries < 3 {
				t.Errorf("tried %d times, want at least 3", tries)
			}
			assertStatus(t, onlyJob(t, pool), "running", 1)
			if got := strings.Count(log.String(), "Failed to save the result"); got != 1 {
				t.Errorf("the lost result is logged %d times, want once:\n%s", got, log)
			}
		})
	}
}

// A handler that finishes at the moment its time ends has done its work.
func TestWorker_ResultAfterTimeout(t *testing.T) {
	for _, tt := range []struct {
		name, status, lastError string
		result                  error
	}{
		{"done", "done", "", nil},
		{"failed for good", "dead", "no such mailbox", Permanent(errors.New("no such mailbox"))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool, c := testutil.NewTestDB(t), newClock()
			w := newTestWorker(pool, c, func(ctx context.Context, _ Job) error {
				<-ctx.Done()
				return tt.result
			})
			w.timeout, w.settle = 0, deadline
			enqueue(t, pool, testKind, nil, c.now())

			mustRunNext(t, w)

			job := onlyJob(t, pool)
			assertStatus(t, job, tt.status, 1)
			if job.lastError != tt.lastError {
				t.Errorf("last_error = %q, want %q", job.lastError, tt.lastError)
			}
		})
	}
}
