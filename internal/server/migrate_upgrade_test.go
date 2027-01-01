package server

import (
	"context"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/migrations"
)

// databaseOfVersion is a database as `firmisto migrate` of the release with that last migration left it.
func databaseOfVersion(t *testing.T, version int64) *pgxpool.Pool {
	t.Helper()
	pool := testutil.NewTestDBAt(t, 20240108201452)
	if _, err := pool.Exec(t.Context(), `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatalf("empty the database: %v", err)
	}
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = db.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS,
		goose.WithTableName(queries.SchemaTable), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(t.Context(), version); err != nil {
		t.Fatal(err)
	}
	return pool
}

// An upgrade that stops in the middle of a migration changes nothing, and runs again.
func TestMigrate_InterruptedIsRepeated(t *testing.T) {
	pool := databaseOfVersion(t, 20270101000016)

	// The next migration drops this table, so it waits for the lock until it is stopped.
	lock, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(context.Background()) }()
	if _, err := lock.Exec(t.Context(), `LOCK TABLE legacy_account IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	stopped, stop := context.WithTimeout(t.Context(), 2*time.Second) // cannot finish while the lock is held
	defer stop()
	if err := migrate(stopped, pool, "up", io.Discard); err == nil {
		t.Fatal("the migration did not wait for the lock")
	}
	if err := lock.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := queries.CheckSchema(t.Context(), pool); err == nil {
		t.Fatal("the schema of the stopped upgrade passes the check")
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
	pool := databaseOfVersion(t, math.MaxInt64) // every migration that this program has
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO migrate_db_version (version_id, is_applied) VALUES (99999999999999, true)`); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := migrate(t.Context(), pool, "up", &out); err == nil || !strings.Contains(err.Error(), "newer Firmisto") {
		t.Errorf("up: %v, printed %q", err, out.String())
	}
}
