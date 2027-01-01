package jobs

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/pkg/logging"
)

// longKinds take as long as there is data. Each worker runs one of them at a time, beside the others,
// so that no email and no document waits for it. The lease is renewed while the handler runs: after a
// crash another worker has the job after one lease, not after the whole time.
var longKinds = map[string]time.Duration{KindExportBuild: 6 * time.Hour}

const renewEvery = time.Minute

// longRunner is the one that takes the long kinds and no other.
func (w *worker) longRunner() *worker {
	runner := *w
	runner.kinds = slices.DeleteFunc(slices.Collect(maps.Keys(longKinds)), func(kind string) bool {
		return !slices.Contains(w.kinds, kind)
	})
	return &runner
}

// renew moves the end of the lease. It ends the handler if another worker has taken the job. Any other
// failure is tried again with the next tick, which comes long before the lease ends.
func (w *worker) renew(work context.Context, job *Job, leaseEnd *time.Time, cancel context.CancelFunc) {
	until := w.now().Add(lease)
	ctx, done := context.WithTimeout(work, w.saveTimeout)
	defer done()
	switch err := w.queries.RenewJob(ctx, job, until); {
	case errors.Is(err, pgx.ErrNoRows):
		cancel()
	case err != nil:
		logJob(logging.Log.Warn().Err(err), *job).Msg("The lease of a job cannot be renewed yet")
	default:
		*leaseEnd = until
	}
}
