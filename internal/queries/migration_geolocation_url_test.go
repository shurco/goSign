package queries

import (
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// Only the address that Firmisto itself wrote goes away.
func TestGeolocationURLMigration_RoundTrip(t *testing.T) {
	const (
		migration = 20261225000008 // the migration under test
		before    = 20261225000007
		seeded    = `{"download_url": "https://git.io/GeoLite2-City.mmdb"}`
		own       = `{"download_url": "https://example.com/db.mmdb"}`
		current   = `SELECT value::text FROM setting WHERE key = 'geolocation'`
	)
	pool := testutil.NewTestDBAt(t, before)
	migrations := schemaMigrations(t, pool)
	if got := text(t, pool, current); got != seeded {
		t.Fatalf("before: %s, want the address of the first settings", got)
	}

	for _, tt := range []struct{ value, up, down string }{
		{seeded, `{}`, seeded},
		{`{"download_url": "https://git.io/GeoLite2-City.mmdb", "last_updated_source": "url"}`, `{"last_updated_source": "url"}`,
			`{"download_url": "https://git.io/GeoLite2-City.mmdb", "last_updated_source": "url"}`},
		{own, own, own},
	} {
		if _, err := pool.Exec(t.Context(), `UPDATE setting SET value = $1 WHERE key = 'geolocation'`, tt.value); err != nil {
			t.Fatal(err)
		}
		if _, err := migrations.UpTo(t.Context(), migration); err != nil {
			t.Fatalf("up: %v", err)
		}
		if got := text(t, pool, current); got != tt.up {
			t.Errorf("up from %s: %s, want %s", tt.value, got, tt.up)
		}
		if _, err := migrations.DownTo(t.Context(), before); err != nil {
			t.Fatalf("down: %v", err)
		}
		if got := text(t, pool, current); got != tt.down {
			t.Errorf("down to %s: %s, want %s", tt.value, got, tt.down)
		}
	}
}
