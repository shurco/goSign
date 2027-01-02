package tasks

import (
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/appdir"
)

// Only a MaxMind license key of the operator starts a download.
func TestPickGeoLite2Settings(t *testing.T) {
	pool := testutil.NewTestDB(t)
	settings := queries.NewSettingQueries(pool)

	assertKey := func(step, want string) {
		t.Helper()
		got, err := pickGeoLite2Settings(t.Context(), pool)
		if err != nil || got.licenseKey != want {
			t.Errorf("%s: got %+v, %v, want the key %q", step, got, err, want)
		}
	}
	save := func(value map[string]any) {
		t.Helper()
		if _, err := settings.PatchGlobalSetting(t.Context(), "geolocation", value, "geolocation"); err != nil {
			t.Fatalf("save settings: %v", err)
		}
	}

	save(map[string]any{"download_url": "https://example.com/db.mmdb"})
	assertKey("an address alone", "")
	if _, err := SyncGeoLite2OnDemand(t.Context(), pool, SyncParams{Force: true}); err == nil || !strings.Contains(err.Error(), "license key") {
		t.Errorf("download without a key: %v, want an error about the license key", err)
	}
	save(map[string]any{"maxmind_license_key": "key"})
	assertKey("key", "key")
	if err := settings.DeleteGeolocationLicenseKey(t.Context()); err != nil {
		t.Fatalf("delete key: %v", err)
	}
	assertKey("deleted key", "")
	if _, err := pool.Exec(t.Context(), `DELETE FROM setting WHERE key = 'geolocation'`); err != nil {
		t.Fatalf("delete settings: %v", err)
	}
	assertKey("no settings", "")
}

// Who starts the download learns which record is bad, and not its value.
func TestSyncGeoLite2OnDemand_PlaintextKey(t *testing.T) {
	pool := testutil.NewTestDB(t)
	t.Setenv("FIRMISTO_DATA_DIR", t.TempDir())
	appdir.Init()
	if _, err := pool.Exec(t.Context(), `UPDATE setting SET value = value || '{"maxmind_license_key":"old-plain-text"}' WHERE key = 'geolocation'`); err != nil {
		t.Fatalf("store plain text: %v", err)
	}

	_, err := SyncGeoLite2OnDemand(t.Context(), pool, SyncParams{})
	if err == nil || !strings.Contains(err.Error(), "geolocation.maxmind_license_key") || strings.Contains(err.Error(), "old-plain-text") {
		t.Errorf("%v, want an error that names the record, without the value", err)
	}
}
