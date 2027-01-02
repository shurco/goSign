package queries

import (
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// The version before would take the link of a change for one that verifies the present address.
func TestChangeEmailMigration_RoundTrip(t *testing.T) {
	const (
		migration = 20261225000007 // the migration under test
		before    = 20261225000006
		insert    = `INSERT INTO email_verification_token (user_id, token, expires_at, new_email) SELECT id, $1, now(), $2 FROM "user"`
	)
	pool := testutil.NewTestDBAt(t, before)
	migrations := schemaMigrations(t, pool)
	exec := func(sql string, args ...any) error {
		_, err := pool.Exec(t.Context(), sql, args...)
		return err
	}
	if err := exec(`INSERT INTO "user" (id, first_name, last_name, email, password) VALUES (gen_random_uuid(), 'a', 'b', 'a@example.com', 'c')`); err != nil {
		t.Fatal(err)
	}

	for _, step := range []string{"up", "up again"} {
		if _, err := migrations.UpTo(t.Context(), migration); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if err := exec(insert, "verify "+step, nil); err != nil {
			t.Errorf("%s: a link that verifies the address: %v", step, err)
		}
		if err := exec(insert, "change "+step, "b@example.com"); err != nil {
			t.Errorf("%s: a change of email: %v", step, err)
		}
		if err := exec(insert, "second", "c@example.com"); err == nil {
			t.Errorf("%s: a user has two changes of email at once", step)
		}
		if _, err := migrations.DownTo(t.Context(), before); err != nil {
			t.Fatalf("down: %v", err)
		}
		if got := text(t, pool, `SELECT string_agg(token, ', ' ORDER BY token DESC) FROM email_verification_token WHERE token LIKE '%' || $1`, step); got != "verify "+step {
			t.Errorf("down after %s: links = %s, want only the one that verifies the address", step, got)
		}
	}
}
