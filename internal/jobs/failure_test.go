package jobs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

func TestWorker_Backoff(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	ids := map[string]bool{}
	w := newTestWorker(pool, c, func(_ context.Context, j Job) error {
		ids[j.ID] = true
		return errors.New("connection refused")
	})
	enqueue(t, pool, testKind, nil, c.now())

	for i, delay := range []time.Duration{
		30 * time.Second, 2 * time.Minute, 10 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour,
	} {
		mustRunNext(t, w)
		job := onlyJob(t, pool)
		assertStatus(t, job, "queued", i+1)
		if job.lastError != "connection refused" {
			t.Errorf("last_error = %q", job.lastError)
		}
		if wait := job.runAt.Sub(c.now()); wait < delay || wait > delay+delay/5 {
			t.Errorf("attempt %d: next one in %s, want %s and up to 20%% more", i+1, wait, delay)
		}
		c.time = job.runAt.Add(-time.Microsecond)
		assertNothingDue(t, w, "before the next attempt")
		c.time = job.runAt
	}
	if len(ids) != 1 {
		t.Errorf("the attempts had %d different ids, want one", len(ids))
	}
}

func TestWorker_DeadAfterSeven(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	w := newTestWorker(pool, c, func(context.Context, Job) error { return errors.New("connection refused") })
	enqueue(t, pool, testKind, nil, c.now())

	for i := range 6 {
		mustRunNext(t, w)
		assertStatus(t, onlyJob(t, pool), "queued", i+1)
		c.advance(48 * time.Hour)
	}
	mustRunNext(t, w)

	job := onlyJob(t, pool)
	assertStatus(t, job, "dead", 7)
	if job.lastError != "connection refused" {
		t.Errorf("last_error = %q", job.lastError)
	}
	c.advance(48 * time.Hour)
	assertNothingDue(t, w, "after the job is dead")
}

func TestWorker_Permanent(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	w := newTestWorker(pool, c, func(context.Context, Job) error { return Permanent(errors.New("no such mailbox")) })
	enqueue(t, pool, testKind, nil, c.now())

	mustRunNext(t, w)
	job := onlyJob(t, pool)
	assertStatus(t, job, "dead", 1)
	if job.lastError != "no such mailbox" {
		t.Errorf("last_error = %q", job.lastError)
	}
}

// PostgreSQL refuses a zero byte and broken UTF-8. Such an error must not keep the result from being saved.
func TestWorker_ErrorText(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	w := newTestWorker(pool, c, func(context.Context, Job) error {
		return errors.New("a\x00b\xff" + strings.Repeat("я", 600))
	})
	enqueue(t, pool, testKind, nil, c.now())

	mustRunNext(t, w)
	job := onlyJob(t, pool)
	assertStatus(t, job, "queued", 1)
	if want := "ab" + strings.Repeat("я", 498); job.lastError != want {
		t.Errorf("last_error has %d characters: %q", len([]rune(job.lastError)), job.lastError)
	}
}

func TestWorker_Panic(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	w := newTestWorker(pool, c, func(context.Context, Job) error { panic("nil template") })
	enqueue(t, pool, testKind, nil, c.now())

	mustRunNext(t, w)
	job := onlyJob(t, pool)
	assertStatus(t, job, "queued", 1)
	if job.lastError != "panic: nil template" {
		t.Errorf("last_error = %q", job.lastError)
	}
}

// The limit holds for a handler that does not look at its context, too.
func TestWorker_Timeout(t *testing.T) {
	pool, c := testutil.NewTestDB(t), newClock()
	stuck := make(chan struct{})
	defer close(stuck)
	w := newTestWorker(pool, c, func(context.Context, Job) error {
		<-stuck
		return nil
	})
	w.timeout, w.settle = 0, 0
	enqueue(t, pool, testKind, nil, c.now())

	mustRunNext(t, w)
	job := onlyJob(t, pool)
	assertStatus(t, job, "queued", 1)
	if job.lastError != context.DeadlineExceeded.Error() {
		t.Errorf("last_error = %q", job.lastError)
	}
}
