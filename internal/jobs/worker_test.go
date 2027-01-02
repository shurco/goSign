package jobs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/testutil"
)

// clock is the time of a test: it moves only when the test moves it.
type clock struct{ time time.Time }

func (c *clock) now() time.Time          { return c.time }
func (c *clock) advance(d time.Duration) { c.time = c.time.Add(d) }

func newClock() *clock { return &clock{time.Date(2027, time.January, 1, 12, 0, 0, 0, time.UTC)} }

// newTestWorker returns a worker with one handler for testKind.
func newTestWorker(pool *pgxpool.Pool, c *clock, h Handler) *worker {
	w := newWorker(pool, map[string]Handler{testKind: h})
	w.now = c.now
	return w
}

// row is what a job looks like in the database.
type row struct {
	id, status, lastError string
	attempts              int
	runAt                 time.Time
	locked, finished      bool
}

func onlyJob(t *testing.T, pool *pgxpool.Pool) row {
	t.Helper()
	var r row
	err := pool.QueryRow(t.Context(), `
		SELECT id, status, coalesce(last_error, ''), attempts, run_at, locked_until IS NOT NULL, finished_at IS NOT NULL
		FROM job
	`).Scan(&r.id, &r.status, &r.lastError, &r.attempts, &r.runAt, &r.locked, &r.finished)
	if err != nil {
		t.Fatalf("read the job: %v", err)
	}
	return r
}

func assertStatus(t *testing.T, got row, status string, attempts int) {
	t.Helper()
	if got.status != status || got.attempts != attempts {
		t.Errorf("job is %s after %d attempts, want %s after %d", got.status, got.attempts, status, attempts)
	}
	if finished := status == "done" || status == "dead"; got.finished != finished {
		t.Errorf("%s job: has finished_at = %t, want %t", got.status, got.finished, finished)
	}
	if running := status == "running"; got.locked != running {
		t.Errorf("%s job: has locked_until = %t, want %t", got.status, got.locked, running)
	}
}

func mustRunNext(t *testing.T, w *worker) {
	t.Helper()
	if !w.runNext(t.Context()) {
		t.Fatal("no job was due")
	}
}

func assertNothingDue(t *testing.T, w *worker, when string) {
	t.Helper()
	if w.runNext(t.Context()) {
		t.Errorf("%s: a job ran", when)
	}
}

func TestWorker_Done(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	var got Job
	w := newTestWorker(pool, c, func(_ context.Context, j Job) error {
		got = j
		return nil
	})
	enqueue(t, pool, testKind, keyed{"a"}, c.now().Add(time.Minute))

	assertNothingDue(t, w, "before run_at")
	c.advance(time.Minute)
	mustRunNext(t, w)
	assertNothingDue(t, w, "after the job is done")

	job := onlyJob(t, pool)
	assertStatus(t, job, "done", 1)
	if got.ID != job.id || got.Kind != testKind || got.Attempt != 1 || string(got.Payload) != `{"key": "a"}` {
		t.Errorf("the handler got %+v with payload %s", got, got.Payload)
	}
}

func TestWorker_LeaseExpired(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	w := newTestWorker(pool, c, func(context.Context, Job) error { return nil })
	enqueue(t, pool, testKind, nil, c.now())
	lost := takeAndCrash(t, w)

	c.advance(5*time.Minute - time.Microsecond)
	assertNothingDue(t, w, "while the first worker holds the job")
	c.advance(time.Microsecond)
	mustRunNext(t, w)

	job := onlyJob(t, pool)
	assertStatus(t, job, "done", 2)
	if job.id != lost.ID {
		t.Errorf("id = %s, want %s", job.id, lost.ID)
	}
}

// takeAndCrash takes the job like a process that dies before it writes the result.
func takeAndCrash(t *testing.T, w *worker) Job {
	t.Helper()
	job, err := w.queries.ClaimJob(t.Context(), []string{testKind}, maxAttempts, w.now(), w.now().Add(lease))
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	return job
}

// A job that kills the process writes no result, but it also ends after seven attempts.
func TestWorker_DeadAfterSevenCrashes(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	w := newTestWorker(pool, c, func(context.Context, Job) error { return nil })
	enqueue(t, pool, testKind, nil, c.now())
	cleanUp := func() {
		t.Helper()
		if err := w.cleanUp(t.Context()); err != nil {
			t.Fatalf("clean up: %v", err)
		}
	}

	for range 6 {
		takeAndCrash(t, w)
		c.advance(lease)
		cleanUp()
	}
	takeAndCrash(t, w)
	cleanUp()
	assertStatus(t, onlyJob(t, pool), "running", 7)

	c.advance(lease)
	assertNothingDue(t, w, "after seven crashes")
	cleanUp()
	job := onlyJob(t, pool)
	assertStatus(t, job, "dead", 7)
	if job.lastError == "" {
		t.Error("a dead job has no last_error")
	}
}

// A slow worker lost its job to another one. Its result changes nothing.
func TestWorker_StaleResultIgnored(t *testing.T) {
	for name, result := range map[string]error{
		"done": nil, "failed": errors.New("too slow"), "failed for good": Permanent(errors.New("too slow")),
	} {
		t.Run(name, func(t *testing.T) {
			pool, c := testutil.NewTestDB(t), newClock()
			var w *worker
			w = newTestWorker(pool, c, func(context.Context, Job) error {
				c.advance(lease)
				if second := takeAndCrash(t, w); second.Attempt != 2 {
					t.Errorf("the second worker has attempt %d, want 2", second.Attempt)
				}
				return result
			})
			enqueue(t, pool, testKind, nil, c.now())

			mustRunNext(t, w)

			job := onlyJob(t, pool)
			assertStatus(t, job, "running", 2)
			if job.lastError != "" {
				t.Errorf("last_error = %q, want none", job.lastError)
			}
		})
	}
}

// During an update an old worker sees jobs of the new version. It leaves them alone.
func TestWorker_UnknownKind(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	done := func(context.Context, Job) error { return nil }
	enqueue(t, pool, "test.new", nil, c.now())

	old := newTestWorker(pool, c, done)
	for range 10 {
		assertNothingDue(t, old, "old worker")
		if err := old.cleanUp(t.Context()); err != nil {
			t.Fatalf("clean up: %v", err)
		}
		c.advance(48 * time.Hour)
	}
	assertStatus(t, onlyJob(t, pool), "queued", 0)

	updated := newWorker(pool, map[string]Handler{testKind: done, "test.new": done})
	updated.now = c.now
	mustRunNext(t, updated)
	assertStatus(t, onlyJob(t, pool), "done", 1)
}

func TestWorker_CleanUp(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	const day = 24 * time.Hour
	for _, job := range []struct {
		kind, status string
		age          time.Duration
	}{
		{"kept", "done", 7*day - time.Second}, {"old", "done", 7*day + time.Second},
		{"kept", "dead", 90*day - time.Second}, {"old", "dead", 90*day + time.Second},
	} {
		if _, err := pool.Exec(t.Context(),
			`INSERT INTO job (kind, payload, status, run_at, finished_at) VALUES ($1, '{}', $2, $3, $3)`,
			job.kind, job.status, c.now().Add(-job.age),
		); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	enqueue(t, pool, "kept", nil, c.now().Add(-365*day))

	if err := newTestWorker(pool, c, nil).cleanUp(t.Context()); err != nil {
		t.Fatalf("clean up: %v", err)
	}
	var kept, old int
	err := pool.QueryRow(t.Context(),
		`SELECT count(*) FILTER (WHERE kind = 'kept'), count(*) FILTER (WHERE kind = 'old') FROM job`).Scan(&kept, &old)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if kept != 3 || old != 0 {
		t.Errorf("kept %d jobs and %d old ones, want 3 and 0", kept, old)
	}
}

// The log tells about jobs that end or wait without an attempt, but not what is in them.
func TestWorker_CleanUpLog(t *testing.T) {
	pool, c, log := testutil.NewTestDB(t), newClock(), testutil.CaptureLog(t)
	cleanUp := func(w *worker) string {
		t.Helper()
		log.Reset()
		if err := w.cleanUp(t.Context()); err != nil {
			t.Fatalf("clean up: %v", err)
		}
		return log.String()
	}
	w := newTestWorker(pool, c, nil)
	enqueue(t, pool, testKind, nil, c.now())
	enqueue(t, pool, "test.later", nil, c.now().Add(time.Hour))
	if got := cleanUp(w); got != "" {
		t.Errorf("nothing to tell, but the log has %s", got)
	}

	enqueue(t, pool, "test.new", keyed{"private"}, c.now())
	enqueue(t, pool, "test.new", keyed{"private too"}, c.now())
	if got := cleanUp(w); !strings.Contains(got, `"kinds":["test.new"]`) || strings.Contains(got, "private") {
		t.Errorf("a kind without a handler: the log has %s", got)
	}
	idle := newWorker(pool, nil)
	idle.now = c.now
	if got := cleanUp(idle); !strings.Contains(got, `"kinds":["test.job","test.new"]`) {
		t.Errorf("a worker without handlers: the log has %s", got)
	}

	if _, err := pool.Exec(t.Context(), `UPDATE job SET status = 'running', attempts = $1, locked_until = run_at WHERE kind = 'test.new'`, maxAttempts); err != nil {
		t.Fatal(err)
	}
	if got := cleanUp(w); !strings.Contains(got, `"jobs":2`) || strings.Contains(got, "private") {
		t.Errorf("jobs of workers that disappeared: the log has %s", got)
	}
}
