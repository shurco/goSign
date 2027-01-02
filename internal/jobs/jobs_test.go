package jobs

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/testutil"
)

const testKind = "test.job"

// keyed is a payload with a key against duplicates.
type keyed struct {
	Key string `json:"key"`
}

func (k keyed) DedupKey() string { return k.Key }

func enqueue(t *testing.T, q Querier, kind string, payload any, runAt time.Time) {
	t.Helper()
	if err := Enqueue(t.Context(), q, kind, payload, runAt); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
}

func countJobs(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM job`).Scan(&count); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	return count
}

func TestEnqueue_TxRollback(t *testing.T) {
	pool := testutil.NewTestDB(t)

	for _, tt := range []struct {
		name   string
		commit bool
		want   int
	}{{"rollback", false, 0}, {"commit", true, 1}} {
		tx, err := pool.Begin(t.Context())
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		enqueue(t, tx, testKind, nil, time.Time{})
		if tt.commit {
			err = tx.Commit(t.Context())
		} else {
			err = tx.Rollback(t.Context())
		}
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := countJobs(t, pool); got != tt.want {
			t.Errorf("after %s: %d jobs, want %d", tt.name, got, tt.want)
		}
	}
}

func TestEnqueue_Dedup(t *testing.T) {
	pool := testutil.NewTestDB(t)

	for _, tt := range []struct {
		name, kind string
		payload    any
		want       int
	}{
		{"first", testKind, keyed{"a"}, 1},
		{"the same key", testKind, keyed{"a"}, 1},
		{"another key", testKind, keyed{"b"}, 2},
		{"the same key of another kind", "test.other", keyed{"a"}, 3},
		{"an empty key", testKind, keyed{}, 4},
		{"an empty key again", testKind, keyed{}, 5},
		{"no key", testKind, "payload", 6},
		{"no key again", testKind, "payload", 7},
	} {
		enqueue(t, pool, tt.kind, tt.payload, time.Time{})
		if got := countJobs(t, pool); got != tt.want {
			t.Errorf("%s: %d jobs, want %d", tt.name, got, tt.want)
		}
	}
}

func TestPermanent(t *testing.T) {
	if err := Permanent(nil); err != nil {
		t.Errorf("Permanent(nil) = %v, want nil", err)
	}
	cause := errors.New("no such mailbox")
	if err := Permanent(cause); !errors.Is(err, cause) || err.Error() != cause.Error() {
		t.Errorf("Permanent hides the cause: %v", err)
	}
}
