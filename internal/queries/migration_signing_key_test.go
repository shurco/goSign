package queries

import (
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

const addSigningKey = `INSERT INTO signing_key (organization_id, kind, cert_der, private_key, fingerprint, not_before, not_after, active)
	VALUES ($1, 'generated', '', 'enc', '', now(), now(), $2)`

// Down keeps the table while there is a key, and an organization has at most one active key.
func TestSigningKey_Migration(t *testing.T) {
	const (
		structure  = `SELECT COALESCE(to_regclass('signing_key')::text, '')`
		beforeKeys = 20261230000003
	)
	pool := testutil.NewTestDB(t)
	migrations := schemaMigrations(t, pool)

	mustExec(t, pool, addSigningKey, testutil.User1.OrganizationID, true)
	mustExec(t, pool, addSigningKey, testutil.User1.OrganizationID, false)
	mustExec(t, pool, addSigningKey, testutil.User2.OrganizationID, true)
	refused(t, pool, "signing_key_one_active", addSigningKey, testutil.User1.OrganizationID, true)

	if _, err := migrations.DownTo(t.Context(), beforeKeys); err == nil || !strings.Contains(err.Error(), "3 row(s)") {
		t.Fatalf("down with keys: %v, want a refusal that counts them", err)
	}
	mustExec(t, pool, `DELETE FROM signing_key`)
	for _, step := range []struct {
		run  func() error
		want string
	}{
		{func() error { _, err := migrations.DownTo(t.Context(), beforeKeys); return err }, ""},
		// A later migration refuses the template of the fixtures.
		{func() error { _, err := migrations.UpTo(t.Context(), beforeDropStorage); return err }, "signing_key"},
	} {
		if err := step.run(); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := text(t, pool, structure); got != step.want {
			t.Errorf("table = %q, want %q", got, step.want)
		}
	}
}
