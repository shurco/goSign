package queries

import "testing"

// The mail server that an early migration wrote goes away, and one that somebody has saved stays.
func TestMigration_ClearSeededSMTP(t *testing.T) {
	const (
		before = 20270101000018
		after  = 20270101000019
		smtp   = `SELECT 'host', value->>'smtp_host' FROM setting WHERE key = 'smtp'`
	)

	for name, want := range map[string]string{"seeded": "", "saved": "localhost"} {
		t.Run(name, func(t *testing.T) {
			db := newOldDB(t)
			up := func(version int64) {
				t.Helper()
				if _, err := db.goose.UpTo(t.Context(), version); err != nil {
					t.Fatalf("up to %d: %v", version, err)
				}
				db.pool.Reset()
			}

			up(before)
			if name == "saved" {
				db.exec(`UPDATE setting SET value = value || '{"smtp_auth": "none"}' WHERE key = 'smtp'`)
			}
			up(after)
			db.assertPairs("mail server", map[string]string{"host": want}, smtp)
		})
	}
}
