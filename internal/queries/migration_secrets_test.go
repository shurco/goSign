package queries

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/shurco/firmisto/internal/testutil"
)

// schemaMigrations moves the schema of the test database up and down.
func schemaMigrations(t *testing.T, pool *pgxpool.Pool) *goose.Provider {
	t.Helper()

	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = db.Close() })
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../migrations"), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatalf("goose provider: %v", err)
	}
	return migrations
}

// The links sent before the migration stop working, and an encrypted secret has room in both directions.
func TestSecrets_Migration(t *testing.T) {
	const (
		migration = 20261225000003 // the migration under test
		before    = 20261225000002
	)
	pool := testutil.NewTestDBAt(t, before)
	migrations := schemaMigrations(t, pool)
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	assertState := func(step string) {
		t.Helper()
		const tokens = `SELECT ((SELECT count(*) FROM password_reset_token) + (SELECT count(*) FROM email_verification_token))::text`
		if got := text(t, pool, tokens); got != "0" {
			t.Errorf("%s: %s tokens are left", step, got)
		}
		if got := text(t, pool, `SELECT string_agg(length(secret)::text, ',') FROM webhook`); got != "3,1000" {
			t.Errorf("%s: length of the secrets = %s, want 3,1000", step, got)
		}
	}
	addTokens := func() {
		t.Helper()
		exec(`INSERT INTO password_reset_token (user_id, token, expires_at) SELECT id, 'token', now() FROM "user"`)
		exec(`INSERT INTO email_verification_token (user_id, token, expires_at) SELECT id, 'token', now() FROM "user"`)
	}

	exec(`INSERT INTO "user" (id, first_name, last_name, email, password) VALUES (gen_random_uuid(), 'a', 'b', 'a@example.com', 'c')`)
	exec(`INSERT INTO organization (id, name) VALUES ('00000000-0000-4000-8000-000000000001', 'Acme')`)
	exec(`INSERT INTO webhook (organization_id, url, secret) VALUES ('00000000-0000-4000-8000-000000000001', 'old', 'old')`)
	addTokens()
	if _, err := migrations.UpTo(t.Context(), migration); err != nil {
		t.Fatalf("up: %v", err)
	}
	exec(`INSERT INTO webhook (organization_id, url, secret) VALUES ('00000000-0000-4000-8000-000000000001', 'new', repeat('e', 1000))`)
	assertState("up")

	// A hash in the database is a working link for the version before.
	addTokens()
	if _, err := migrations.DownTo(t.Context(), before); err != nil {
		t.Fatalf("down: %v", err)
	}
	assertState("down")
	if _, err := migrations.UpTo(t.Context(), migration); err != nil {
		t.Fatalf("up again: %v", err)
	}
	assertState("up again")
}
