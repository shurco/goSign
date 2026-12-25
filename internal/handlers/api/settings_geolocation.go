package api

import (
	"context"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	workerv1 "github.com/shurco/gosign/internal/rpc/workerv1"
	"github.com/shurco/gosign/pkg/appdir"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// UpdateGeolocationRequest is the request body for updating geolocation settings.
type UpdateGeolocationRequest struct {
	MaxMindLicenseKey string `json:"maxmind_license_key,omitempty"` // Optional: MaxMind license key
	DownloadURL       string `json:"download_url,omitempty"`        // Optional: Download URL
	DownloadMethod    string `json:"download_method,omitempty"`     // Optional: "maxmind" or "url"
}

// UpdateGeolocation updates geolocation settings (global settings in DB)
// @Summary Update geolocation settings
// @Description Updates geolocation download method and credentials - global settings
// @Tags settings
// @Accept json
// @Produce json
// @Param body body UpdateGeolocationRequest true "Geolocation settings"
// @Success 200 {object} map[string]any
// @Router /v1/server/settings/geolocation [put]
func (h *SettingsHandler) UpdateGeolocation(c fiber.Ctx) error {
	var req UpdateGeolocationRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	// Get current geolocation settings
	currentSettings, err := h.settingQueries.GetGlobalSetting(c.Context(), "geolocation")
	if err != nil {
		currentSettings = make(map[string]any)
	}

	// Update only provided fields
	licenseKey := strings.TrimSpace(req.MaxMindLicenseKey)
	downloadURL := strings.TrimSpace(req.DownloadURL)
	downloadMethod := strings.TrimSpace(req.DownloadMethod)

	if licenseKey != "" {
		currentSettings["maxmind_license_key"] = licenseKey
	}
	if downloadURL != "" {
		currentSettings["download_url"] = downloadURL
	}
	if downloadMethod != "" {
		currentSettings["download_method"] = downloadMethod
	}

	// Check if at least one field is provided
	if len(currentSettings) == 0 {
		return webutil.Response(c, fiber.StatusBadRequest, "At least one field must be provided", nil)
	}

	// Save to database
	if err := h.settingQueries.UpdateGlobalSetting(c.Context(), "geolocation", currentSettings, "geolocation"); err != nil {
		log.Error().Err(err).Msg("Failed to update geolocation settings in database")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to save settings", nil)
	}

	log.Info().
		Str("method", downloadMethod).
		Bool("has_license_key", licenseKey != "").
		Bool("has_download_url", downloadURL != "").
		Msg("Geolocation settings updated in database")

	return webutil.Response(c, fiber.StatusOK, "geolocation_settings", map[string]any{
		"status": "updated",
	})
}

// DownloadGeoLite2Request request body for downloading the GeoLite2 database.
// Method selects the source: "url" (direct or archive URL) or "maxmind"
// (official MaxMind API, license key from request or saved settings).
// When omitted, "url" is assumed if url is set, otherwise "maxmind".
type DownloadGeoLite2Request struct {
	Method     string `json:"method,omitempty" validate:"omitempty,oneof=url maxmind"`
	URL        string `json:"url,omitempty" validate:"omitempty,url"`
	LicenseKey string `json:"license_key,omitempty"`
	Force      bool   `json:"force,omitempty"`
}

// geoLite2SyncTimeout bounds the worker download RPC (the network download
// itself can take minutes).
const geoLite2SyncTimeout = 6 * time.Minute

// DownloadGeoLite2 downloads the GeoLite2 database from a URL or MaxMind.
// The download is performed by the worker (gRPC); across worker replicas
// only one download runs at a time.
// @Summary Download GeoLite2 database
// @Description Downloads GeoLite2-City.mmdb via the worker from a URL (method=url) or from MaxMind (method=maxmind)
// @Tags settings
// @Accept json
// @Produce json
// @Param body body DownloadGeoLite2Request true "Download request"
// @Success 200 {object} map[string]any
// @Router /v1/server/settings/geolocation/download [post]
func (h *SettingsHandler) DownloadGeoLite2(c fiber.Ctx) error {
	var req DownloadGeoLite2Request
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}
	if err := webutil.ValidateStruct(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, err.Error(), nil)
	}

	if h.worker == nil {
		return webutil.Response(c, fiber.StatusServiceUnavailable, "Worker is not available", nil)
	}

	method := req.Method
	if method == "" {
		if req.URL != "" {
			method = "url"
		} else {
			method = "maxmind"
		}
	}
	if method == "url" && req.URL == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Field 'url' is required for method 'url'", nil)
	}

	ctx, cancel := context.WithTimeout(c.Context(), geoLite2SyncTimeout)
	defer cancel()

	resp, err := h.worker.SyncGeoLite2(ctx, &workerv1.SyncGeoLite2Request{
		Force:      req.Force,
		Method:     method,
		Url:        req.URL,
		LicenseKey: strings.TrimSpace(req.LicenseKey), // empty: the worker takes the saved one
	})
	if err != nil {
		log.Error().Err(err).Str("method", method).Msg("GeoLite2 download via worker failed")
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
		log.Info().Str("method", method).Msg("GeoLite2 database downloaded via worker")
		return webutil.Response(c, fiber.StatusOK, "database_downloaded", map[string]any{
			"status": "success",
			"path":   appdir.GeoLite2(),
		})
	}
}

// DeleteGeolocationMaxMindKey removes the saved MaxMind license key.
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
