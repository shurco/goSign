package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/testutil"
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
