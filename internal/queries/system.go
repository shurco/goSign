package queries

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SystemQueries is ...
type SystemQueries struct {
	*pgxpool.Pool
}

// DatabaseTime is the time by the clock of the database, as it is at the moment of the answer.
func (q *SystemQueries) DatabaseTime(ctx context.Context) (now time.Time, err error) {
	return now, q.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
}
