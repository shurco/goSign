package queries

import (
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// A change of email that a change of the password had ended stays ended without the counters.
func TestSessionMigration_EndsStaleEmailChanges(t *testing.T) {
	pool := testutil.NewTestDBAt(t, 20270101000013)
	migrations := schemaMigrations(t, pool)
	mustExec(t, pool, `
		WITH people AS (
			INSERT INTO "user" (first_name, last_name, email, password, session_version)
			VALUES ('a', 'b', 'stale@example.com', 'c', 2), ('a', 'b', 'fresh@example.com', 'c', 2)
			RETURNING id, email
		)
		INSERT INTO email_verification_token (user_id, token, expires_at, new_email, session_version)
		SELECT id, email, now() + interval '1 hour', 'new-' || email, CASE email WHEN 'stale@example.com' THEN 1 ELSE 2 END FROM people`)

	if _, err := migrations.UpTo(t.Context(), 20270101000014); err != nil {
		t.Fatal(err)
	}
	got := text(t, pool, `SELECT string_agg(token, ', ') FROM email_verification_token WHERE used_at IS NULL`)
	if got != "fresh@example.com" {
		t.Errorf("open changes of email = %q, want only the fresh one", got)
	}
}
