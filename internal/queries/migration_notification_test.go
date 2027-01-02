package queries

import (
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// Nothing ever wrote to the table, so a row in it is a surprise and stops the migration.
func TestNotificationMigration_RoundTrip(t *testing.T) {
	const (
		migration = 20261225000006 // the migration under test
		before    = 20261225000005
		structure = `SELECT concat_ws(E'\n',
			(SELECT string_agg(concat_ws(' ', column_name, udt_name, character_maximum_length, is_nullable, column_default), E'\n' ORDER BY ordinal_position)
			 FROM information_schema.columns WHERE table_name = 'notification'),
			(SELECT string_agg(indexdef, E'\n' ORDER BY indexname) FROM pg_indexes WHERE tablename = 'notification'))`
	)
	pool := testutil.NewTestDBAt(t, before)
	migrations := schemaMigrations(t, pool)
	want := text(t, pool, structure)
	if strings.Count(want, "\n") != 18 { // 16 columns and 3 indexes
		t.Fatalf("structure = %s", want)
	}

	if _, err := pool.Exec(t.Context(), `INSERT INTO notification (type, recipient) VALUES ('email', 'a@example.com')`); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.UpTo(t.Context(), migration); err == nil || !strings.Contains(err.Error(), "1 row(s)") {
		t.Fatalf("up with a row: %v, want a refusal that counts it", err)
	}
	if got := text(t, pool, `SELECT recipient FROM notification`); got != "a@example.com" {
		t.Errorf("the row after the refusal = %q", got)
	}
	if _, err := pool.Exec(t.Context(), `DELETE FROM notification`); err != nil {
		t.Fatal(err)
	}

	for _, step := range []string{"up", "up again"} {
		if _, err := migrations.UpTo(t.Context(), migration); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if got := text(t, pool, structure); got != "" {
			t.Errorf("%s: structure = %s, want none", step, got)
		}
		if _, err := migrations.DownTo(t.Context(), before); err != nil {
			t.Fatalf("down: %v", err)
		}
		if got := text(t, pool, structure); got != want {
			t.Errorf("down: structure = %s, want %s", got, want)
		}
	}
}
