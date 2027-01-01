package queries

import (
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// The migration writes the addresses of users in lower case.
func TestTwoFactorMigration_LowercasesEmail(t *testing.T) {
	pool := testutil.NewTestDBAt(t, beforeTwoFactor)
	migrations := schemaMigrations(t, pool)
	mustExec(t, pool, `
		INSERT INTO "user" (first_name, last_name, email, password)
		VALUES ('a', 'b', 'Old.Person@Example.com', 'c')`)

	if _, err := migrations.UpTo(t.Context(), twoFactor); err != nil {
		t.Fatalf("up: %v", err)
	}
	if got := text(t, pool, `SELECT email FROM "user"`); got != "old.person@example.com" {
		t.Errorf("email = %q, want it in lower case", got)
	}
}
