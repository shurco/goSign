package tasks

import (
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/appdir"
)

func TestPickGeoLite2Settings(t *testing.T) {
	pool := testutil.NewTestDB(t)
	settings := queries.NewSettingQueries(pool)

	assertPicked := func(step, wantMethod, wantKey, wantURL string) {
		t.Helper()
		got, err := pickGeoLite2Settings(t.Context(), pool)
		if err != nil || got.method != wantMethod || got.licenseKey != wantKey || got.downloadURL != wantURL {
			t.Errorf("%s: got %+v, %v, want %q, %q, %q", step, got, err, wantMethod, wantKey, wantURL)
		}
	}
	save := func(value map[string]any) {
		t.Helper()
		if _, err := settings.PatchGlobalSetting(t.Context(), "geolocation", value, "geolocation"); err != nil {
			t.Fatalf("save settings: %v", err)
		}
	}

	save(map[string]any{"maxmind_license_key": "key", "download_url": "https://example.com/db.mmdb"})
	assertPicked("key and URL", "maxmind", "key", "")
	if err := settings.DeleteGeolocationLicenseKey(t.Context()); err != nil {
		t.Fatalf("delete key: %v", err)
	}
	assertPicked("deleted key", "url", "", "https://example.com/db.mmdb")
	save(map[string]any{"download_url": ""})
	assertPicked("nothing", "", "", "")
	if _, err := pool.Exec(t.Context(), `DELETE FROM setting WHERE key = 'geolocation'`); err != nil {
		t.Fatalf("delete settings: %v", err)
	}
	assertPicked("no settings", "", "", "")
}

// Who starts the download learns which record is bad, and not its value.
func TestSyncGeoLite2OnDemand_PlaintextKey(t *testing.T) {
	pool := testutil.NewTestDB(t)
	t.Setenv("FIRMISTO_DATA_DIR", t.TempDir())
	appdir.Init()
	if _, err := pool.Exec(t.Context(), `UPDATE setting SET value = value || '{"maxmind_license_key":"old-plain-text"}' WHERE key = 'geolocation'`); err != nil {
		t.Fatalf("store plain text: %v", err)
	}

	for _, method := range []string{"", "maxmind"} {
		_, err := SyncGeoLite2OnDemand(t.Context(), pool, SyncParams{Method: method})
		if err == nil || !strings.Contains(err.Error(), "geolocation.maxmind_license_key") || strings.Contains(err.Error(), "old-plain-text") {
			t.Errorf("method %q: %v, want an error that names the record, without the value", method, err)
		}
	}
}
