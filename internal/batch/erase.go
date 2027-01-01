package batch

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
)

// rowsLife is how long the data of the rows is kept after a bulk send has ended, and of one that was never
// started after its upload.
const rowsLife = 30 * 24 * time.Hour

// Purge erases the data of the rows of the bulk sends that are old enough: the cells, the errors and the
// column names. The bulk send, its counts and the links to its documents stay. The worker calls it regularly.
//
// ponytail: the end of a bulk send that has sent all is noted here, so up to an interval of the worker late.
func Purge(ctx context.Context, pool *pgxpool.Pool) error {
	q := queries.NewBatchQueries(pool)
	lost := queries.RowError{Code: codeSendFailed, Message: notSent}
	if err := q.FailLost(ctx, jobs.KindBatchRow, lost); err != nil {
		return err
	}
	if err := q.End(ctx, ""); err != nil {
		return err
	}
	return q.Erase(ctx, rowsLife)
}
