package queries

import (
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// The tokens of Google and GitHub go, and the links to the accounts stay.
func TestOAuthTokens_Migration(t *testing.T) {
	const (
		migration = 20261225000004 // the migration under test
		before    = 20261225000003
	)
	pool := testutil.NewTestDBAt(t, before)
	migrations := schemaMigrations(t, pool)
	for _, query := range []string{
		`INSERT INTO "user" (id, first_name, last_name, email, password) VALUES (gen_random_uuid(), 'a', 'b', 'a@example.com', 'c')`,
		`INSERT INTO oauth_account (user_id, provider, provider_user_id, access_token, refresh_token, expires_at) SELECT id, 'google', '1', 'a', 'r', now() FROM "user"`,
	} {
		if _, err := pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	const (
		links   = `SELECT string_agg(provider || provider_user_id, ',') FROM oauth_account`
		columns = `SELECT count(*)::text FROM information_schema.columns WHERE table_name = 'oauth_account' AND column_name IN ('access_token', 'refresh_token', 'expires_at')`
	)
	assertState := func(step, wantColumns string) {
		t.Helper()
		if got := text(t, pool, links); got != "google1" {
			t.Errorf("%s: links = %s, want google1", step, got)
		}
		if got := text(t, pool, columns); got != wantColumns {
			t.Errorf("%s: %s columns for the tokens, want %s", step, got, wantColumns)
		}
	}

	if _, err := migrations.UpTo(t.Context(), migration); err != nil {
		t.Fatalf("up: %v", err)
	}
	assertState("up", "0")
	if _, err := migrations.DownTo(t.Context(), before); err != nil {
		t.Fatalf("down: %v", err)
	}
	assertState("down", "3")
	if got := text(t, pool, `SELECT num_nonnulls(access_token, refresh_token, expires_at)::text FROM oauth_account`); got != "0" {
		t.Errorf("down: %s values came back, want empty columns", got)
	}
	if _, err := migrations.UpTo(t.Context(), migration); err != nil {
		t.Fatalf("up again: %v", err)
	}
	assertState("up again", "0")
}
