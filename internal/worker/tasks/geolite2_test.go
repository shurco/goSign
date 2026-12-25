package tasks

import (
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

func TestPickGeoLite2Settings(t *testing.T) {
	pool := testutil.NewTestDB(t)
	settings := queries.NewSettingQueries(pool)

	assertPicked := func(step, wantMethod, wantKey, wantURL string) {
		t.Helper()
		method, key, url, _ := pickGeoLite2Settings(t.Context(), pool)
		if method != wantMethod || key != wantKey || url != wantURL {
			t.Errorf("%s: got %q, %q, %q, want %q, %q, %q", step, method, key, url, wantMethod, wantKey, wantURL)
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
}

// The error goes to the settings page, and the URL has the license key in it.
func TestFetchGeoLite2_ErrorWithoutURL(t *testing.T) {
	for _, base := range []string{"http://127.0.0.1:1/db", "http://127.0.0.1:bad/db"} {
		err := fetchGeoLite2(t.Context(), base+"?license_key=hidden", t.TempDir()+"/db.mmdb", nil)
		if err == nil || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%s: %v, want an error without the URL", base, err)
		}
	}
}
