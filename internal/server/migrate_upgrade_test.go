package server

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

// A migration that stops in the middle changes nothing, and runs again.
func TestMigrate_InterruptedIsRepeated(t *testing.T) {
	pool := testutil.NewEmptyTestDB(t)

	// The last table of the schema. The migration waits for this transaction until it is stopped.
	lock, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(context.Background()) }()
	if _, err := lock.Exec(t.Context(), `CREATE TABLE export (id int)`); err != nil {
		t.Fatal(err)
	}
	stopped, stop := context.WithTimeout(t.Context(), 2*time.Second) // cannot finish while the table is held
	defer stop()
	if err := migrate(stopped, pool, "up", io.Discard); err == nil {
		t.Fatal("the migration did not wait for the other transaction")
	}
	if err := lock.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := queries.CheckSchema(t.Context(), pool); err == nil {
		t.Fatal("the schema of the stopped migration passes the check")
	}

	if err := migrate(t.Context(), pool, "up", io.Discard); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if err := queries.CheckSchema(t.Context(), pool); err != nil {
		t.Errorf("after the second run: %v", err)
	}
}

// An older Firmisto must not call the database of a newer one up to date.
func TestMigrate_NewerDatabase(t *testing.T) {
	pool := testutil.NewEmptyTestDB(t)
	if err := migrate(t.Context(), pool, "up", io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO migrate_db_version (version_id, is_applied) VALUES (99999999999999, true)`); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := migrate(t.Context(), pool, "up", &out); err == nil || !strings.Contains(err.Error(), "newer Firmisto") {
		t.Errorf("up: %v, printed %q", err, out.String())
	}
}
