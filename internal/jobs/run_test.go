package jobs

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/testutil"
)

// deadline ends a test that hangs. Nothing waits for it when the code works.
const deadline = 30 * time.Second

// start runs the worker in the background. stop asks it to stop, wait returns when it has.
func start(t *testing.T, w *worker) (stop, wait func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	stopped := make(chan error, 1)
	go func() { stopped <- w.run(ctx) }()
	return cancel, func() {
		t.Helper()
		if err := receive(t, stopped, "the worker to stop"); err != nil {
			t.Errorf("run: %v", err)
		}
	}
}

func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(deadline):
		t.Fatalf("waited too long for %s", what)
		panic("unreachable")
	}
}

func countStatus(t *testing.T, pool *pgxpool.Pool, status string, attempts int) int {
	t.Helper()
	var count int
	err := pool.QueryRow(t.Context(), `SELECT count(*) FROM job WHERE status = $1 AND attempts = $2`, status, attempts).Scan(&count)
	if err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	return count
}

func TestWorker_TwoWorkersOnce(t *testing.T) {
	const total = 200
	pool := testutil.NewTestDB(t)
	for range total {
		enqueue(t, pool, testKind, nil, time.Time{})
	}

	var (
		mu   sync.Mutex
		runs = map[string]int{}
		all  = make(chan struct{})
	)
	handler := func(_ context.Context, j Job) error {
		mu.Lock()
		defer mu.Unlock()
		if runs[j.ID]++; len(runs) == total && runs[j.ID] == 1 {
			close(all)
		}
		return nil
	}
	var stops, waits []func()
	for range 2 {
		stop, wait := start(t, newWorker(pool, map[string]Handler{testKind: handler}))
		stops, waits = append(stops, stop), append(waits, wait)
	}
	receive(t, all, "all jobs")
	for _, stop := range stops {
		stop()
	}
	for _, wait := range waits {
		wait()
	}

	mu.Lock()
	defer mu.Unlock()
	for id, count := range runs {
		if count != 1 {
			t.Errorf("job %s ran %d times", id, count)
		}
	}
	if done := countStatus(t, pool, "done", 1); done != total {
		t.Errorf("%d jobs are done after one attempt, want %d", done, total)
	}
}

// Jobs that do not finish in time go back to the queue and lose no attempt, whether the handler
// obeys its context or not. A stopping worker takes no more jobs.
func TestWorker_ShutdownReturnsJobs(t *testing.T) {
	const total = concurrency + 2
	pool := testutil.NewTestDB(t)
	for range total {
		enqueue(t, pool, testKind, nil, time.Time{})
	}
	started, stuck := make(chan int, total), make(chan struct{})
	defer close(stuck)
	var (
		mu    sync.Mutex
		count int
	)
	w := newWorker(pool, map[string]Handler{testKind: func(ctx context.Context, _ Job) error {
		mu.Lock()
		count++
		number := count
		mu.Unlock()
		started <- number
		if number%2 == 0 {
			<-stuck
			return nil
		}
		<-ctx.Done()
		return ctx.Err()
	}})
	w.grace = 0

	stop, wait := start(t, w)
	for range concurrency {
		receive(t, started, "the handlers")
	}
	if running := countStatus(t, pool, "running", 1); running != concurrency {
		t.Errorf("%d jobs run, want %d", running, concurrency)
	}
	stop()
	wait()

	if queued := countStatus(t, pool, "queued", 0); queued != total {
		t.Errorf("%d jobs are in the queue without a lost attempt, want %d", queued, total)
	}
	if len(started) != 0 {
		t.Error("the worker took a job after the stop")
	}
}

func TestWorker_ShutdownFinishesJob(t *testing.T) {
	pool := testutil.NewTestDB(t)
	enqueue(t, pool, testKind, nil, time.Time{})
	started, finish := make(chan struct{}), make(chan struct{})
	w := newWorker(pool, map[string]Handler{testKind: func(ctx context.Context, _ Job) error {
		close(started)
		<-finish
		return ctx.Err()
	}})
	w.grace = deadline

	stop, wait := start(t, w)
	receive(t, started, "the handler")
	stop()
	close(finish)
	wait()

	assertStatus(t, onlyJob(t, pool), "done", 1)
}

// Run executes what was registered.
func TestRun_Registered(t *testing.T) {
	pool := testutil.NewTestDB(t)
	ran := make(chan struct{})
	Register(testKind, func(context.Context, Job) error {
		close(ran)
		return nil
	})
	t.Cleanup(func() { delete(registered, testKind) })
	enqueue(t, pool, testKind, nil, time.Time{})

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- Run(ctx, pool) }()
	receive(t, ran, "the job")
	stop()
	if err := receive(t, stopped, "Run"); err != nil {
		t.Errorf("Run: %v", err)
	}
	assertStatus(t, onlyJob(t, pool), "done", 1)
}

// A database without the table stops the worker at the start.
func TestRun_NoTable(t *testing.T) {
	pool := testutil.NewTestDBAt(t, 20261225000001)
	if err := Run(t.Context(), pool); err == nil {
		t.Error("Run without the table job: no error")
	}
}

// Receivers that do not answer and large files hold only a part of the worker, so the emails go out.
func TestWorker_SlowJobsLeaveRoom(t *testing.T) {
	pool := testutil.NewTestDB(t)
	maxSlow := slowKinds[KindWebhookDeliver]
	for range concurrency {
		for kind := range slowKinds {
			enqueue(t, pool, kind, nil, time.Now().Add(-time.Hour)) // first in the queue
		}
	}
	silent, held, mailed := make(chan struct{}), make(chan struct{}, 2*concurrency), make(chan struct{})
	hold := func(context.Context, Job) error {
		held <- struct{}{}
		<-silent
		return nil
	}
	stop, wait := start(t, newWorker(pool, map[string]Handler{
		KindWebhookDeliver: hold,
		KindDocumentSeal:   hold,
		testKind: func(context.Context, Job) error {
			close(mailed)
			return nil
		},
	}))
	for range maxSlow {
		receive(t, held, "the slow jobs")
	}
	enqueue(t, pool, testKind, nil, time.Time{})
	receive(t, mailed, "the email")
	if running := countStatus(t, pool, "running", 1); running > maxSlow+1 { // the email may still be saved
		t.Errorf("%d jobs run, want at most %d slow ones", running, maxSlow)
	}
	close(silent)
	stop()
	wait()
}

// Two large documents have no room in the memory of a worker together. The others wait in the queue: they
// all end with their first attempt.
func TestWorker_OneSealAtATime(t *testing.T) {
	takers := 0
	for i := range concurrency {
		w := &worker{kinds: []string{testKind, KindDocumentSeal}}
		if slices.Contains(w.runner(i).kinds, KindDocumentSeal) {
			takers++
		}
	}
	if takers != 1 {
		t.Errorf("%d of the runners take documents, want 1", takers)
	}

	pool := testutil.NewTestDB(t)
	for range concurrency {
		enqueue(t, pool, KindDocumentSeal, nil, time.Time{})
	}
	var running atomic.Int32
	sealed := make(chan struct{}, concurrency)
	stop, wait := start(t, newWorker(pool, map[string]Handler{KindDocumentSeal: func(context.Context, Job) error {
		defer running.Add(-1)
		if running.Add(1) > 1 {
			t.Error("two documents are sealed at the same time")
		}
		sealed <- struct{}{}
		return nil
	}}))
	for range concurrency {
		receive(t, sealed, "the documents")
	}
	stop()
	wait()
	if done := countStatus(t, pool, "done", 1); done != concurrency {
		t.Errorf("%d jobs are done with one attempt, want %d", done, concurrency)
	}
}
