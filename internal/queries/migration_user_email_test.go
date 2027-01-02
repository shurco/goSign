package queries

import (
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/shurco/firmisto/internal/testutil"
)

// Two users whose addresses differ only in the case stop the migration, and it names them.
func TestUserEmail_Migration(t *testing.T) {
	const userEmail = 20261225000001 // the migration under test

	pool := testutil.NewTestDB(t)
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = db.Close() })
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../migrations"), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatalf("goose provider: %v", err)
	}
	insert := func(email string) error {
		_, err := pool.Exec(t.Context(), `INSERT INTO "user" (first_name, email, password) VALUES ('Test', $1, 'hash')`, email)
		return err
	}
	down := func() {
		t.Helper()
		if _, err := migrations.DownTo(t.Context(), tenant); err != nil {
			t.Fatalf("down: %v", err)
		}
	}

	// Files stop the Down of their table.
	if _, err := pool.Exec(t.Context(), `DELETE FROM file`); err != nil {
		t.Fatal(err)
	}
	down()
	for _, email := range []string{"ann@example.com", "Ann@Example.com"} {
		if err := insert(email); err != nil {
			t.Fatalf("old schema: insert %s: %v", email, err)
		}
	}
	if _, err := migrations.UpTo(t.Context(), userEmail); err == nil || !strings.Contains(err.Error(), "Ann@Example.com, ann@example.com") {
		t.Fatalf("up with two spellings of one address: %v, want an error that names them", err)
	}

	if _, err := pool.Exec(t.Context(), `DELETE FROM "user" WHERE email = 'ann@example.com'`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := migrations.UpTo(t.Context(), userEmail); err != nil {
			t.Fatalf("up: %v", err)
		}
		if insert("ann@example.com") == nil {
			t.Error("a second user has the address in another case")
		}
		// Only the case of ASCII letters: the lower case of the Kelvin sign is an ASCII k.
		if err := insert("\u212a@example.com"); err != nil {
			t.Errorf("another address: %v", err)
		}
		if _, err := pool.Exec(t.Context(), `DELETE FROM "user" WHERE email = $1`, "\u212a@example.com"); err != nil {
			t.Fatal(err)
		}
		down()
		if insert("Ann@Example.com") == nil {
			t.Error("down: two users have the same address")
		}
	}
}
