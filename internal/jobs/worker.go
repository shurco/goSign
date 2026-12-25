package jobs

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/utils"
)

const (
	concurrency    = 4
	pollInterval   = time.Second
	handlerTimeout = 2 * time.Minute
	// lease is how long a job belongs to the worker that took it. Then the worker counts as dead.
	lease = 5 * time.Minute

	// saveTimeout limits writing a result. With shutdownGrace it fits into the time to stop.
	saveTimeout   = 3 * time.Second
	shutdownGrace = utils.ShutdownTimeout - saveTimeout

	cleanUpInterval = time.Minute
	keepDone        = 7 * 24 * time.Hour
	keepDead        = 90 * 24 * time.Hour

	maxErrorLength = 500 // characters
)

// retryDelays are the pauses after the first, the second and the following failures.
var retryDelays = [...]time.Duration{
	30 * time.Second, 2 * time.Minute, 10 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour,
}

const maxAttempts = len(retryDelays) + 1

// worker runs the jobs of one process. Tests change the time and the limits.
type worker struct {
	queries  *queries.JobQueries
	handlers map[string]Handler
	kinds    []string
	now      func() time.Time
	timeout  time.Duration
	grace    time.Duration
}

func newWorker(pool *pgxpool.Pool, handlers map[string]Handler) *worker {
	return &worker{
		queries:  queries.NewJobQueries(pool),
		handlers: handlers,
		kinds:    slices.Collect(maps.Keys(handlers)),
		now:      time.Now,
		timeout:  handlerTimeout,
		grace:    shutdownGrace,
	}
}

// Run runs jobs until ctx ends. Then it takes no new ones, gives the running ones a few seconds
// to finish and puts the rest back into the queue. Any number of processes can do this together.
// It gives an error only if it cannot start.
func Run(ctx context.Context, pool *pgxpool.Pool) error {
	return newWorker(pool, maps.Clone(registered)).run(ctx)
}

func (w *worker) run(ctx context.Context) error {
	if err := w.cleanUp(ctx); err != nil && ctx.Err() == nil {
		return fmt.Errorf("jobs: start: %w", err)
	}

	// Running jobs outlive ctx by the grace period.
	work, abort := context.WithCancel(context.WithoutCancel(ctx))
	defer abort()

	var wg sync.WaitGroup
	for range concurrency {
		wg.Go(func() { w.runJobs(ctx, work) })
	}
	wg.Go(func() { w.cleanUpRegularly(ctx) })

	<-ctx.Done()
	timer := time.AfterFunc(w.grace, abort)
	defer timer.Stop()
	wg.Wait()
	return nil
}

// runJobs runs one job after another until ctx ends, and looks for new ones every pollInterval.
func (w *worker) runJobs(ctx, work context.Context) {
	for ctx.Err() == nil {
		if w.runNext(work) {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(pollInterval):
		}
	}
}

// runNext runs one job. It returns false if none is due.
//
// A kind without a handler is never taken: during an update an old worker can meet a job of the
// new version. Such a job waits, loses no attempt and shows up as overdue in /health.
func (w *worker) runNext(work context.Context) bool {
	now := w.now()
	job, err := w.queries.ClaimJob(work, w.kinds, maxAttempts, now, now.Add(lease))
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			logging.Log.Err(err).Msg("Failed to take a job")
		}
		return false
	}

	result := w.call(work, job)

	// The result must be saved even if work has just ended.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(work), saveTimeout)
	defer cancel()
	err = w.save(ctx, job, result, work.Err() != nil)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		logJob(logging.Log.Warn(), job).Msg("A job took too long and went to another worker, its result is ignored")
	case err != nil:
		logJob(logging.Log.Err(err), job).Msg("Failed to save the result of a job")
	}
	return true
}

// call runs the handler and waits for it no longer than the timeout, even if the handler
// does not look at its context.
func (w *worker) call(work context.Context, job Job) error {
	ctx, cancel := context.WithTimeout(work, w.timeout)
	defer cancel()

	result := make(chan error, 1)
	go func() { result <- callHandler(ctx, w.handlers[job.Kind], job) }()

	select {
	case err := <-result:
		return err
	case <-ctx.Done():
	}
	select {
	case err := <-result: // it finished at the last moment
		return err
	default:
		return ctx.Err()
	}
}

// callHandler turns a panic of the handler into an error.
func callHandler(ctx context.Context, handler Handler, job Job) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
			logJob(logging.Log.Error(), job).Bytes("stack", debug.Stack()).Msg("A job handler panicked")
		}
	}()
	return handler(ctx, job)
}

// save writes what the attempt gave. aborted means that the worker stops and cut the handler off.
func (w *worker) save(ctx context.Context, job Job, result error, aborted bool) error {
	switch {
	case result == nil:
		return w.queries.FinishJob(ctx, job, w.now())
	case aborted && !isPermanent(result):
		return w.queries.ReturnJob(ctx, job)
	case job.Attempt >= maxAttempts || isPermanent(result):
		logJob(logging.Log.Err(result), job).Msg("A job failed for good")
		return w.queries.KillJob(ctx, job, w.now(), errorText(result))
	default:
		logJob(logging.Log.Warn().Err(result), job).Msg("A job failed and will run again")
		return w.queries.RetryJob(ctx, job, w.now().Add(retryDelay(job.Attempt)), errorText(result))
	}
}

func logJob(e *zerolog.Event, job Job) *zerolog.Event {
	return e.Str("kind", job.Kind).Str("id", job.ID).Int("attempt", job.Attempt)
}

// retryDelay is the pause after the given attempt. Up to 20 % more keeps jobs that failed
// together from coming back together.
func retryDelay(attempt int) time.Duration {
	delay := retryDelays[attempt-1]
	return delay + rand.N(delay/5)
}

// errorText makes an error fit for the database, which refuses zero bytes and broken UTF-8.
func errorText(err error) string {
	text := strings.ReplaceAll(strings.ToValidUTF8(err.Error(), ""), "\x00", "")
	if runes := []rune(text); len(runes) > maxErrorLength {
		return string(runes[:maxErrorLength])
	}
	return text
}

func (w *worker) cleanUpRegularly(ctx context.Context) {
	ticker := time.NewTicker(cleanUpInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.cleanUp(ctx); err != nil && ctx.Err() == nil {
				logging.Log.Err(err).Msg("Failed to clean up the jobs")
			}
		}
	}
}

// cleanUp ends the jobs that nobody will finish and deletes the old ones.
func (w *worker) cleanUp(ctx context.Context) error {
	now := w.now()
	if err := w.queries.KillLostJobs(ctx, maxAttempts, now); err != nil {
		return err
	}
	return w.queries.DeleteFinishedJobs(ctx, now.Add(-keepDone), now.Add(-keepDead))
}
