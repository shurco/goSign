package jobs

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/testutil"
)

// clicked is a payload with a key that a person may use again after a minute.
type clicked struct {
	oncePerMinute
	Text string `json:"text"`
}

func (clicked) DedupKey() string { return "button" }

type windowJob struct {
	id, payload, status string
	attempts            int
	due, finished       bool
}

func keyedJob(t *testing.T, pool *pgxpool.Pool) windowJob {
	t.Helper()
	var j windowJob
	if err := pool.QueryRow(t.Context(), `
		SELECT id, payload->>'text', status, attempts, run_at <= now() + interval '1 second', finished_at IS NOT NULL OR last_error IS NOT NULL FROM job
	`).Scan(&j.id, &j.payload, &j.status, &j.attempts, &j.due, &j.finished); err != nil {
		t.Fatalf("read job: %v", err)
	}
	if count := countJobs(t, pool); count != 1 {
		t.Fatalf("%d jobs, want 1", count)
	}
	return j
}

func TestEnqueue_DedupWindow(t *testing.T) {
	for _, tt := range []struct {
		name, state string // what became of the first job
		again       bool
	}{
		{"queued a moment ago", `created_at = now() - interval '59 seconds'`, false},
		{"done a moment ago", `created_at = now() - interval '59 seconds', status = 'done', attempts = 1, finished_at = now()`, false},
		{"done", `created_at = now() - interval '61 seconds', status = 'done', attempts = 1, finished_at = now()`, true},
		{"dead", `created_at = now() - interval '61 seconds', status = 'dead', attempts = 7, finished_at = now(), last_error = 'x'`, true},
		{"waits for a retry", `created_at = now() - interval '61 seconds', attempts = 5, run_at = now() + interval '6 hours', last_error = 'x'`, true},
		{"runs now", `created_at = now() - interval '61 seconds', status = 'running', attempts = 1, locked_until = now() + interval '1 minute'`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool := testutil.NewTestDB(t)
			enqueue(t, pool, testKind, clicked{Text: "first"}, time.Time{})
			if _, err := pool.Exec(t.Context(), `UPDATE job SET `+tt.state); err != nil {
				t.Fatalf("set state: %v", err)
			}
			before := keyedJob(t, pool)

			enqueue(t, pool, testKind, clicked{Text: "second"}, time.Time{})
			after := keyedJob(t, pool)
			if !tt.again && after != before {
				t.Errorf("the job is %+v, want %+v", after, before)
			}
			// Another email has another id: a mailbox drops a repeated Message-ID.
			if want := (windowJob{after.id, "second", "queued", 0, true, false}); tt.again && (after != want || after.id == before.id) {
				t.Errorf("the job is %+v, want a new one: %+v", after, want)
			}
		})
	}
}

func TestEnqueue_DedupWindowAtOnce(t *testing.T) {
	pool := testutil.NewTestDB(t)
	enqueue(t, pool, testKind, clicked{Text: "first"}, time.Time{})
	if _, err := pool.Exec(t.Context(), `UPDATE job SET created_at = now() - interval '61 seconds', status = 'done', finished_at = now()`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := Enqueue(t.Context(), pool, testKind, clicked{Text: "second"}, time.Time{}); err != nil {
				t.Errorf("enqueue: %v", err)
			}
		})
	}
	wg.Wait()
	if got := keyedJob(t, pool); got.status != "queued" {
		t.Errorf("the job is %+v, want one that is queued", got)
	}
}

func TestRunDue(t *testing.T) {
	pool := testutil.NewTestDB(t)
	var ran []string
	Register("test.run_due", func(_ context.Context, j Job) error {
		ran = append(ran, string(j.Payload))
		if len(ran) == 1 {
			return errors.New("try again")
		}
		return nil
	})
	t.Cleanup(func() { delete(registered, "test.run_due") })
	now := time.Now()
	enqueue(t, pool, "test.run_due", "a", now)
	enqueue(t, pool, "test.run_due", "b", now)
	enqueue(t, pool, "test.run_due", "later", now.Add(time.Hour))

	for _, tt := range []struct {
		at   time.Time
		want int
	}{{now, 2}, {now.Add(time.Minute), 3}, {now.Add(time.Hour), 4}} {
		RunDue(t.Context(), pool, tt.at)
		if len(ran) != tt.want {
			t.Errorf("at %v: ran %q, want %d", tt.at.Sub(now), ran, tt.want)
		}
	}
}
