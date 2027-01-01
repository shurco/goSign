package queries

import (
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/shurco/firmisto/internal/testutil"
)

// Down keeps the table while it has jobs that did not run yet.
func TestJob_Migration(t *testing.T) {
	const (
		job       = 20261225000002 // the migration under test
		beforeJob = 20261225000001
	)
	pool := testutil.NewTestDBAt(t, job)
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = db.Close() })
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../migrations"), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatalf("goose provider: %v", err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}

	exec(`INSERT INTO job (kind, payload, run_at, status) VALUES ('a', '{}', now(), 'queued'), ('b', '{}', now(), 'running'), ('c', '{}', now(), 'done')`)
	if _, err := migrations.DownTo(t.Context(), beforeJob); err == nil || !strings.Contains(err.Error(), "2 unfinished jobs") {
		t.Fatalf("down with unfinished jobs: %v, want an error that counts them", err)
	}

	exec(`DELETE FROM job WHERE status IN ('queued', 'running')`)
	if _, err := migrations.DownTo(t.Context(), beforeJob); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := migrations.UpTo(t.Context(), job); err != nil {
		t.Fatalf("up again: %v", err)
	}
	exec(`INSERT INTO job (kind, payload, run_at) VALUES ('a', '{}', now())`)
}
