package queries

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/migrations"
)

// CheckSchema compares the migrations of the database with those built into the program.
func TestCheckSchema_OldAndNew(t *testing.T) {
	pool := testutil.NewEmptyTestDB(t)
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS,
		goose.WithTableName(SchemaTable), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}

	check := func(state, want string) {
		t.Helper()
		err := CheckSchema(t.Context(), pool)
		switch {
		case want == "" && err != nil:
			t.Errorf("%s: %v", state, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%s: %v, want an error with %q", state, err, want)
		}
	}

	check("empty database", "run `firmisto migrate`")
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	check("up to date", "")
	if _, err := pool.Exec(t.Context(), `CREATE TABLE applied AS SELECT * FROM migrate_db_version;
		DELETE FROM migrate_db_version WHERE version_id > 0`); err != nil {
		t.Fatal(err)
	}
	check("one migration behind", "run `firmisto migrate`")
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO migrate_db_version (version_id, is_applied) SELECT version_id, is_applied FROM applied WHERE version_id > 0`); err != nil {
		t.Fatal(err)
	}
	check("applied again", "")
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO migrate_db_version (version_id, is_applied) VALUES (99999999999999, true)`); err != nil {
		t.Fatal(err)
	}
	check("made by a newer Firmisto", "newer Firmisto")
}
