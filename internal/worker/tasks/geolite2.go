// Package tasks contains scheduled maintenance tasks executed by the worker.
package tasks

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/appdir"
	"github.com/shurco/firmisto/pkg/geolocation"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/netguard"
	"github.com/shurco/firmisto/pkg/utils"
)

// SyncGeoLite2 downloads or refreshes the GeoLite2 database when needed:
// immediately when the file is missing, otherwise on Wednesday and Saturday
// (once per day). It downloads from MaxMind with the license key of the
// operator, which is read from the database. Without a key it does nothing.
func SyncGeoLite2(ctx context.Context, pool *pgxpool.Pool, log *logging.Logger) {
	dbPath := appdir.GeoLite2()

	// If file is missing, we should try to download regardless of timestamps.
	_, statErr := os.Stat(dbPath)
	missing := statErr != nil

	settings, err := pickGeoLite2Settings(ctx, pool)
	if err != nil {
		log.Warn().Err(err).Msg("GeoLite2 settings cannot be read")
		return
	}
	if settings.licenseKey == "" {
		// Not configured; nothing to do.
		return
	}

	if !missing && !shouldForceGeoLite2UpdateToday(time.Now().UTC(), settings.lastUpdatedAt) {
		return
	}

	if err := downloadGeoLite2(ctx, pool, settings.licenseKey); err != nil {
		log.Warn().Err(err).Msg("GeoLite2 update failed")
	}
}

func shouldForceGeoLite2UpdateToday(now time.Time, lastUpdatedAt string) bool {
	// Only update on Wednesday and Saturday (unless file is missing, handled by caller).
	if now.Weekday() != time.Wednesday && now.Weekday() != time.Saturday {
		return false
	}

	// If we can't parse the last update timestamp, run the update.
	if lastUpdatedAt == "" {
		return true
	}
	ts, err := time.Parse(time.RFC3339, lastUpdatedAt)
	if err != nil {
		return true
	}
	ts = ts.UTC()

	// Only run once per scheduled day.
	return ts.Year() != now.Year() || ts.Month() != now.Month() || ts.Day() != now.Day()
}

// SyncOutcome is the result of an on-demand GeoLite2 sync.
type SyncOutcome int

const (
	SyncOutcomeSuccess SyncOutcome = iota
	// SyncOutcomeSkipped means the database already exists and force was not set.
	SyncOutcomeSkipped
)

// SyncParams are explicit overrides for an on-demand GeoLite2 sync.
// Zero values fall back to the settings saved in the database.
type SyncParams struct {
	Force      bool
	LicenseKey string
}

// SyncGeoLite2OnDemand downloads the database using explicit params, falling
// back to saved settings for anything not provided. Unlike SyncGeoLite2 it
// ignores the weekday schedule; the caller is expected to hold the
// cross-replica maintenance lock.
func SyncGeoLite2OnDemand(ctx context.Context, pool *pgxpool.Pool, p SyncParams) (SyncOutcome, error) {
	dbPath := appdir.GeoLite2()
	if _, err := os.Stat(dbPath); err == nil && !p.Force {
		return SyncOutcomeSkipped, nil
	}

	licenseKey := p.LicenseKey
	if licenseKey == "" {
		settings, err := pickGeoLite2Settings(ctx, pool)
		if err != nil {
			return 0, err
		}
		licenseKey = settings.licenseKey
	}
	if licenseKey == "" {
		return 0, fmt.Errorf("maxmind license key is not provided and not configured")
	}

	if err := downloadGeoLite2(ctx, pool, licenseKey); err != nil {
		return 0, err
	}
	return SyncOutcomeSuccess, nil
}

// updateGlobalGeolocationLastUpdate stores the last download time in the global setting table (key geolocation).
func updateGlobalGeolocationLastUpdate(ctx context.Context, pool *pgxpool.Pool, updatedAt time.Time) {
	// Best effort: the database is downloaded, a date that is not written does not undo that.
	_, _ = pool.Exec(ctx, `
		UPDATE setting
		SET value = value || jsonb_build_object('last_updated_at', $1::text)
		WHERE key = 'geolocation'
	`, updatedAt.UTC().Format(time.RFC3339))
}

// geoLite2Settings are the license key of the operator. An empty key means that nothing is configured.
type geoLite2Settings struct {
	licenseKey, lastUpdatedAt string
}

// pickGeoLite2Settings reads the global geolocation settings.
func pickGeoLite2Settings(ctx context.Context, pool *pgxpool.Pool) (geoLite2Settings, error) {
	value, err := queries.NewSettingQueries(pool).GetGlobalSetting(ctx, "geolocation")
	if errors.Is(err, pgx.ErrNoRows) {
		return geoLite2Settings{}, nil
	}
	if err != nil {
		return geoLite2Settings{}, err
	}

	return geoLite2Settings{
		licenseKey:    strings.TrimSpace(utils.GetStringFromMap(value, "maxmind_license_key", "")),
		lastUpdatedAt: utils.GetStringFromMap(value, "last_updated_at", ""),
	}, nil
}

func downloadGeoLite2(ctx context.Context, pool *pgxpool.Pool, licenseKey string) error {
	baseDir := appdir.Base()
	dbPath := appdir.GeoLite2()

	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return fmt.Errorf("failed to create base directory: %w", err)
	}

	downloadURL := fmt.Sprintf("https://download.maxmind.com/app/geoip_download?edition_id=GeoLite2-City&license_key=%s&suffix=tar.gz", url.QueryEscape(licenseKey))

	fmt.Println("├─[🌍] Updating GeoLite2 database")

	if err := newGeoLite2Client(netguard.Public).fetch(ctx, downloadURL, dbPath); err != nil {
		return err
	}

	updateGlobalGeolocationLastUpdate(ctx, pool, time.Now())
	return nil
}

// geoLite2Client downloads the database. MaxMind redirects to its storage, which is checked like any address.
type geoLite2Client struct {
	http                     *http.Client
	maxDownload, maxUnpacked int64 // bytes
}

func newGeoLite2Client(policy netguard.Policy) geoLite2Client {
	const maxRedirects = 5
	client := netguard.Client(policy, 5*time.Minute)
	// MaxMind answers with a redirect to its storage.
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return http.ErrUseLastResponse
		}
		req.Header.Del("Referer") // it is the address before, with the license key
		return nil
	}
	return geoLite2Client{http: client, maxDownload: 200 << 20, maxUnpacked: 500 << 20}
}

// fetch downloads the database and stores it at dbPath. It is staged next to dbPath, checked and
// then renamed, so after any error the database before stays, and readers (this and other worker
// replicas via the shared volume) never see a part of a file.
// No error has the address or an answer of the server in it: both can repeat the license key.
func (c geoLite2Client) fetch(ctx context.Context, downloadURL, dbPath string) error {
	// A worker that was killed leaves its file. Only one download runs at a time, see withMaintenanceLock.
	if stale, err := filepath.Glob(dbPath + ".tmp-*"); err == nil {
		for _, path := range stale {
			_ = os.Remove(path)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return errors.New("the download address of the GeoLite2 database is not valid")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("failed to download GeoLite2 database: %w", netguard.Describe(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GeoLite2 download returned status %d", resp.StatusCode)
	}

	stagePath := dbPath + ".tmp-" + rand.Text()
	defer func() { _ = os.Remove(stagePath) }()
	if err := geolocation.SaveDatabase(http.MaxBytesReader(nil, resp.Body, c.maxDownload), stagePath, c.maxUnpacked); err != nil {
		return err
	}
	if err := os.Rename(stagePath, dbPath); err != nil {
		return fmt.Errorf("failed to replace database file: %w", err)
	}
	return nil
}
