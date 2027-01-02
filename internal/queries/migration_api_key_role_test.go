package queries

import (
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// A key from before the roles keeps the rights that every key had, a new one without a role gets
// the smallest.
func TestAPIKeyRoleMigration_RoundTrip(t *testing.T) {
	const (
		migration    = 20270101000003 // the migration under test
		before       = 20270101000001
		organization = `00000000-0000-4000-8000-000000000001`
		insert       = `INSERT INTO api_key (organization_id, name, key_hash) VALUES ('` + organization + `', $1, $1)`
		read         = `SELECT role || ' ' || hint FROM api_key WHERE name = $1`
	)
	pool := testutil.NewTestDBAt(t, before)
	migrations := schemaMigrations(t, pool)
	if _, err := pool.Exec(t.Context(), `INSERT INTO organization (id, name) VALUES ('`+organization+`', 'o')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), insert, "old"); err != nil {
		t.Fatal(err)
	}

	if _, err := migrations.UpTo(t.Context(), migration); err != nil {
		t.Fatalf("up: %v", err)
	}
	pool.Reset() // drop statements prepared on the other schema
	if _, err := pool.Exec(t.Context(), insert, "new"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"old": "admin ", "new": "viewer "} {
		if got := text(t, pool, read, name); got != want {
			t.Errorf("%s key = %q, want %q", name, got, want)
		}
	}
	if _, err := pool.Exec(t.Context(), `UPDATE api_key SET role = 'owner'`); err == nil {
		t.Error("the role owner was taken")
	}

	if _, err := migrations.DownTo(t.Context(), before); err != nil {
		t.Fatalf("down: %v", err)
	}
	pool.Reset()
	// The old code gives every key full rights, so only the one that had them stays on.
	for name, want := range map[string]string{"old": "true", "new": "false"} {
		if got := text(t, pool, `SELECT enabled::text FROM api_key WHERE name = $1`, name); got != want {
			t.Errorf("%s key after down: enabled = %s, want %s", name, got, want)
		}
	}
}
