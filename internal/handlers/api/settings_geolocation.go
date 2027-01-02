package api

import (
	"context"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	workerv1 "github.com/shurco/firmisto/internal/rpc/workerv1"
	"github.com/shurco/firmisto/pkg/appdir"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// UpdateGeolocationRequest is the request body for updating geolocation settings.
type UpdateGeolocationRequest struct {
	MaxMindLicenseKey string `json:"maxmind_license_key"` // MaxMind license key of the operator
}

// UpdateGeolocation updates geolocation settings (global settings in DB)
// @Summary Update geolocation settings
// @Description Saves the MaxMind license key with which the GeoLite2 database is downloaded - global settings
// @Tags settings
// @Accept json
// @Produce json
// @Param body body UpdateGeolocationRequest true "Geolocation settings"
// @Success 200 {object} map[string]any
// @Router /v1/server/settings/geolocation [put]
func (h *SettingsHandler) UpdateGeolocation(c fiber.Ctx) error {
	var req UpdateGeolocationRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	licenseKey := strings.TrimSpace(req.MaxMindLicenseKey)
	if licenseKey == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Field 'maxmind_license_key' is required", nil)
	}

	// Save to database
	patch := map[string]any{"maxmind_license_key": licenseKey}
	if _, err := h.settingQueries.PatchGlobalSetting(c.Context(), "geolocation", patch, "geolocation"); err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to save settings")
	}

	log.Info().Msg("Geolocation settings updated in database")

	return webutil.Response(c, fiber.StatusOK, "geolocation_settings", map[string]any{
		"status": "updated",
	})
}

// DownloadGeoLite2Request request body for downloading the GeoLite2 database from MaxMind.
// Without a license key the saved one is used.
type DownloadGeoLite2Request struct {
	LicenseKey string `json:"license_key,omitempty"`
	Force      bool   `json:"force,omitempty"`
}

// geoLite2SyncTimeout bounds the worker download RPC (the network download
// itself can take minutes).
const geoLite2SyncTimeout = 6 * time.Minute

// DownloadGeoLite2 downloads the GeoLite2 database from MaxMind.
// The download is performed by the worker (gRPC); across worker replicas
// only one download runs at a time.
// @Summary Download GeoLite2 database
// @Description Downloads GeoLite2-City.mmdb from MaxMind via the worker
// @Tags settings
// @Accept json
// @Produce json
// @Param body body DownloadGeoLite2Request true "Download request"
// @Success 200 {object} map[string]any
// @Router /v1/server/settings/geolocation/download [post]
func (h *SettingsHandler) DownloadGeoLite2(c fiber.Ctx) error {
	var req DownloadGeoLite2Request
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	if h.worker == nil {
		return webutil.Response(c, fiber.StatusServiceUnavailable, "Worker is not available", nil)
	}

	ctx, cancel := context.WithTimeout(c.Context(), geoLite2SyncTimeout)
	defer cancel()

	resp, err := h.worker.SyncGeoLite2(ctx, &workerv1.SyncGeoLite2Request{
		Force:      req.Force,
		LicenseKey: strings.TrimSpace(req.LicenseKey), // empty: the worker takes the saved one
	})
	if err != nil {
		log.Error().Err(err).Msg("GeoLite2 download via worker failed")
		return webutil.Response(c, fiber.StatusBadRequest, "Failed to download GeoLite2 database", map[string]any{"error": err.Error()})
	}

	switch resp.GetStatus() {
	case workerv1.SyncStatus_SYNC_STATUS_SKIPPED:
		return webutil.Response(c, fiber.StatusOK, "database_already_exists", map[string]any{
			"status":  "skipped",
			"message": "GeoLite2 database already exists",
			"path":    appdir.GeoLite2(),
		})
	case workerv1.SyncStatus_SYNC_STATUS_BUSY:
		return webutil.Response(c, fiber.StatusConflict, "update_in_progress", map[string]any{
			"status":  "busy",
			"message": "Another worker replica is updating the database right now",
		})
	default:
		log.Info().Msg("GeoLite2 database downloaded via worker")
		return webutil.Response(c, fiber.StatusOK, "database_downloaded", map[string]any{
			"status": "success",
			"path":   appdir.GeoLite2(),
		})
	}
}

// DeleteGeolocationMaxMindKey removes the saved MaxMind license key.
// @Summary Delete the MaxMind license key
// @Tags settings
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/server/settings/geolocation/maxmind-key [delete]
func (h *SettingsHandler) DeleteGeolocationMaxMindKey(c fiber.Ctx) error {
	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	if err := h.settingQueries.DeleteGeolocationLicenseKey(c.Context()); err != nil {
		log.Error().Err(err).Msg("Failed to delete MaxMind license key")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to delete key", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "deleted", map[string]any{
		"status": "deleted",
	})
}
