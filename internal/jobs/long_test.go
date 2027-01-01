package jobs

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

// A long job renews its lease while it runs, and no ordinary runner takes it.
func TestLongJob_RenewsLease(t *testing.T) {
	pool := testutil.NewTestDB(t)
	if err := Enqueue(t.Context(), pool, KindExportBuild, Export{OrgID: "o", ExportID: "e"}, time.Time{}); err != nil {
		t.Fatal(err)
	}

	lockedUntil := func(ctx context.Context) (until time.Time) {
		if err := pool.QueryRow(ctx, `SELECT locked_until FROM job WHERE kind = $1`, KindExportBuild).Scan(&until); err != nil {
			t.Error(err)
		}
		return until
	}
	w := newWorker(pool, map[string]Handler{KindExportBuild: func(ctx context.Context, _ Job) error {
		first := lockedUntil(ctx)
		for deadline := time.Now().Add(10 * time.Second); !lockedUntil(ctx).After(first); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Error("the lease was not renewed")
				break
			}
		}
		return nil
	}})
	w.renewEvery = 20 * time.Millisecond

	for i := range concurrency {
		if kinds := w.runner(i).kinds; len(kinds) != 0 {
			t.Errorf("runner %d takes %v", i, kinds)
		}
	}
	if !w.longRunner().runNext(t.Context()) {
		t.Fatal("the job was not taken")
	}
	var status string
	if err := pool.QueryRow(t.Context(), `SELECT status FROM job WHERE kind = $1`, KindExportBuild).Scan(&status); err != nil || status != "done" {
		t.Errorf("status %q, %v, want done", status, err)
	}
}

// A bulk send brings a thousand rows at once. They have a runner of their own, so no finished PDF and no
// webhook waits behind them.
func TestWorker_BulkRowsBesideTheOthers(t *testing.T) {
	w := &worker{kinds: []string{testKind, KindDocumentSeal, KindBatchRow}}
	for i := range concurrency {
		if slices.Contains(w.runner(i).kinds, KindBatchRow) {
			t.Errorf("runner %d takes rows of bulk sends", i)
		}
	}
	if kinds := w.bulkRunner().kinds; !slices.Equal(kinds, []string{KindBatchRow}) {
		t.Errorf("the runner of bulk sends takes %v", kinds)
	}
}
