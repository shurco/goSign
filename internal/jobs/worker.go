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

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/utils"
)

const (
	concurrency    = 4
	pollInterval   = time.Second
	handlerTimeout = 2 * time.Minute
	// lease is how long a job belongs to the worker that took it. Then the worker counts as dead.
	lease = 5 * time.Minute

	// settleTime is how long a handler whose context has ended may take to return its result.
	settleTime = 500 * time.Millisecond
	// saveTimeout limits one try to write a result, and all tries after the process began to stop.
	saveTimeout = 3 * time.Second
	savePause   = 500 * time.Millisecond
	// shutdownGrace is what the other two leave to the running handlers of the time to stop.
	shutdownGrace = utils.ShutdownTimeout - settleTime - saveTimeout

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

	timeout, grace, settle, saveTimeout, savePause, renewEvery time.Duration
}

func newWorker(pool *pgxpool.Pool, handlers map[string]Handler) *worker {
	return &worker{
		queries:     queries.NewJobQueries(pool),
		handlers:    handlers,
		kinds:       slices.Collect(maps.Keys(handlers)),
		now:         time.Now,
		timeout:     handlerTimeout,
		grace:       shutdownGrace,
		settle:      settleTime,
		saveTimeout: saveTimeout,
		savePause:   savePause,
		renewEvery:  renewEvery,
	}
}

// Run runs jobs until ctx ends. Then it takes no new ones, gives the running ones a few seconds
// to finish and puts the rest back into the queue. Any number of processes can do this together.
// It gives an error only if it cannot start.
func Run(ctx context.Context, pool *pgxpool.Pool) error {
	return newWorker(pool, maps.Clone(registered)).run(ctx)
}

// RunDue runs the jobs that are due at the given time, one after another, and returns. It is for
// tests, which must not wait for a worker.
func RunDue(ctx context.Context, pool *pgxpool.Pool, at time.Time) {
	w := newWorker(pool, maps.Clone(registered))
	w.now = func() time.Time { return at }
	for w.runNext(ctx) {
	}
}

func (w *worker) run(ctx context.Context) error {
	if err := w.cleanUp(ctx); err != nil && ctx.Err() == nil {
		return fmt.Errorf("jobs: start: %w", err)
	}

	// Running jobs outlive ctx by the grace period.
	work, abort := context.WithCancel(context.WithoutCancel(ctx))
	defer abort()

	var wg sync.WaitGroup
	for i := range concurrency {
		runner := w.runner(i)
		wg.Go(func() { runner.runJobs(ctx, work) })
	}
	for _, beside := range []*worker{w.longRunner(), w.bulkRunner()} {
		if len(beside.kinds) > 0 {
			wg.Go(func() { beside.runJobs(ctx, work) })
		}
	}
	wg.Go(func() { w.cleanUpRegularly(ctx) })

	<-ctx.Done()
	timer := time.AfterFunc(w.grace, abort)
	defer timer.Stop()
	wg.Wait()
	return nil
}

// runner is one of those that take jobs at the same time. Only the first ones take a slow kind, and none
// of them a long one or a row of a bulk send, see longRunner and bulkRunner.
func (w *worker) runner(number int) *worker {
	runner := *w
	runner.kinds = slices.DeleteFunc(slices.Clone(w.kinds), func(kind string) bool {
		limit, slow := slowKinds[kind]
		_, long := longKinds[kind]
		return long || kind == KindBatchRow || slow && number >= limit
	})
	return &runner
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
// new version. Such a job waits, loses no attempt and makes /health answer "delayed".
func (w *worker) runNext(work context.Context) bool {
	now := w.now()
	leaseEnd := now.Add(lease)
	job, err := w.queries.ClaimJob(work, w.kinds, maxAttempts, now, leaseEnd)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			logging.Log.Err(err).Msg("Failed to take a job")
		}
		return false
	}

	result := w.call(work, &job, &leaseEnd)

	err = w.save(work, job, leaseEnd, w.outcome(job, result, work.Err() != nil))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		logJob(logging.Log.Warn(), job).Msg("The result of a job changed nothing: another worker has the job, or an earlier try saved it")
	case err != nil:
		logJob(logging.Log.Err(err), job).Msg("Failed to save the result of a job")
	}
	return true
}

// call runs the handler. When the time is over it waits a moment for the real result, but not
// longer: the handler may not look at its context. The lease of a long kind is renewed meanwhile.
func (w *worker) call(work context.Context, job *Job, leaseEnd *time.Time) error {
	timeout, renew := w.timeout, (<-chan time.Time)(nil)
	if long, ok := longKinds[job.Kind]; ok {
		ticker := time.NewTicker(w.renewEvery)
		defer ticker.Stop()
		timeout, renew = long, ticker.C
	}
	ctx, cancel := context.WithTimeout(work, timeout)
	defer cancel()

	result := make(chan error, 1)
	go func(job Job) { result <- callHandler(ctx, w.handlers[job.Kind], job) }(*job)

	for waiting := true; waiting; {
		select {
		case err := <-result:
			return err
		case <-renew:
			w.renew(work, job, leaseEnd, cancel)
		case <-ctx.Done():
			waiting = false
		}
	}
	select {
	case err := <-result:
		return err
	case <-time.After(w.settle):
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

// outcome decides what the result means for the job, and returns the statement that writes it.
// aborted means that the worker stops and cut the handler off.
func (w *worker) outcome(job Job, result error, aborted bool) func(context.Context) error {
	now := w.now()
	switch {
	case result == nil:
		return func(ctx context.Context) error { return w.queries.FinishJob(ctx, job, now) }
	case aborted && !isPermanent(result):
		return func(ctx context.Context) error { return w.queries.ReturnJob(ctx, job) }
	case IsFinal(job, result):
		logJob(logging.Log.Err(result), job).Msg("A job failed for good")
		return func(ctx context.Context) error { return w.queries.KillJob(ctx, job, now, errorText(result)) }
	default:
		logJob(logging.Log.Warn().Err(result), job).Msg("A job failed and will run again")
		runAt := now.Add(retryDelay(job.Attempt))
		return func(ctx context.Context) error { return w.queries.RetryJob(ctx, job, runAt, errorText(result)) }
	}
}

// save repeats write while the database fails: a lost result would run the job again, and send
// its email twice. It gives up when the lease ends, or saveTimeout after work has ended.
func (w *worker) save(work context.Context, job Job, leaseEnd time.Time, write func(context.Context) error) error {
	limit, cancel := context.WithCancel(context.WithoutCancel(work))
	defer cancel()
	stop := context.AfterFunc(work, func() { time.AfterFunc(w.saveTimeout, cancel) })
	defer stop()

	for logged := false; ; {
		ctx, done := context.WithTimeout(limit, w.saveTimeout)
		err := write(ctx)
		done()
		if err == nil || errors.Is(err, pgx.ErrNoRows) || !w.now().Before(leaseEnd) {
			return err
		}
		if !logged {
			logJob(logging.Log.Warn().Err(err), job).Msg("The result of a job cannot be saved yet, trying again")
			logged = true
		}
		select {
		case <-limit.Done():
			return err
		case <-time.After(w.savePause):
		}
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

// cleanUp ends the jobs that nobody will finish, deletes the old ones, and logs the kinds of
// jobs that wait for a handler this worker does not have.
func (w *worker) cleanUp(ctx context.Context) error {
	now := w.now()
	lost, err := w.queries.KillLostJobs(ctx, maxAttempts, now)
	if err != nil {
		return err
	}
	if lost > 0 {
		logging.Log.Error().Int64("jobs", lost).Msg("Jobs failed for good: their workers disappeared during the last attempt")
	}
	unknown, err := w.queries.OverdueKindsExcept(ctx, w.kinds, now)
	if err != nil {
		return err
	}
	if len(unknown) > 0 {
		logging.Log.Warn().Strs("kinds", unknown).Msg("Jobs are overdue, and this worker has no handler for them")
	}
	return w.queries.DeleteFinishedJobs(ctx, now.Add(-keepDone), now.Add(-keepDead))
}
