package api

import (
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/queries"
	workerv1 "github.com/shurco/gosign/internal/rpc/workerv1"
	"github.com/shurco/gosign/pkg/appdir"
	"github.com/shurco/gosign/pkg/notification"
	"github.com/shurco/gosign/pkg/utils"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// SettingsHandler handles the settings of the whole server.
// GeoLite2 operations (download, refresh) are delegated to the worker via
// gRPC; the server process never touches the database file itself.
type SettingsHandler struct {
	notificationSvc *notification.Service
	worker          workerv1.WorkerServiceClient
	settingQueries  *queries.SettingQueries
}

// NewSettingsHandler creates new handler; worker may be nil (GeoLite2
// download endpoints respond 503 until workers are reachable).
func NewSettingsHandler(notificationSvc *notification.Service, worker workerv1.WorkerServiceClient, settingQueries *queries.SettingQueries) *SettingsHandler {
	return &SettingsHandler{
		notificationSvc: notificationSvc,
		worker:          worker,
		settingQueries:  settingQueries,
	}
}

// Get returns current settings
// @Summary Get server settings
// @Description Returns the settings of the server
// @Tags settings
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/server/settings [get]
func (h *SettingsHandler) Get(c fiber.Ctx) error {
	safSettings := make(map[string]any)

	// Get global settings from database (SMTP, SMS, Storage, Geolocation)
	if h.settingQueries != nil {
		globalSettings, err := h.settingQueries.GetAllGlobalSettings(c.Context())
		if err != nil {
			return queryFailure(c, err, "Settings not found", "Failed to load settings")
		}
		if len(globalSettings) > 0 {
			// Email/SMTP settings
			if smtpMap, ok := globalSettings["smtp"]; ok {
				safSettings["email"] = map[string]any{
					"provider":   utils.GetStringFromMap(smtpMap, "provider", ""),
					"smtp_host":  utils.GetStringFromMap(smtpMap, "smtp_host", ""),
					"smtp_port":  utils.GetStringFromMap(smtpMap, "smtp_port", ""),
					"smtp_user":  utils.GetStringFromMap(smtpMap, "smtp_user", ""),
					"from_email": utils.GetStringFromMap(smtpMap, "from_email", ""),
					"from_name":  utils.GetStringFromMap(smtpMap, "from_name", ""),
					// the password is hidden
					"smtp_pass_set": utils.GetStringFromMap(smtpMap, "smtp_pass", "") != "",
				}
			}

			// SMS settings
			if smsMap, ok := globalSettings["sms"]; ok {
				safSettings["sms"] = map[string]any{
					"twilio_enabled":        utils.GetBoolFromMap(smsMap, "twilio_enabled", false),
					"twilio_account_sid":    utils.GetStringFromMap(smsMap, "twilio_account_sid", ""),
					"twilio_from_number":    utils.GetStringFromMap(smsMap, "twilio_from_number", ""),
					"twilio_auth_token_set": utils.GetStringFromMap(smsMap, "twilio_auth_token", "") != "",
				}
			}

			// Storage settings (local path is fixed ./lc_uploads, not exposed)
			if storageMap, ok := globalSettings["storage"]; ok {
				safSettings["storage"] = map[string]any{
					"provider": utils.GetStringFromMap(storageMap, "provider", ""),
					"bucket":   utils.GetStringFromMap(storageMap, "bucket", ""),
					"region":   utils.GetStringFromMap(storageMap, "region", ""),
					// access_key_id and secret_access_key are hidden
					"secret_access_key_set": utils.GetStringFromMap(storageMap, "secret_access_key", "") != "",
				}
			}

			// Geolocation settings (global; paths next to executable)
			if geolocMap, ok := globalSettings["geolocation"]; ok {
				safSettings["geolocation"] = map[string]any{
					"base_dir":                appdir.Base(),
					"db_path":                 appdir.GeoLite2(),
					"maxmind_license_key_set": utils.GetStringFromMap(geolocMap, "maxmind_license_key", "") != "",
					"download_url":            utils.GetStringFromMap(geolocMap, "download_url", ""),
					"download_method":         utils.GetStringFromMap(geolocMap, "download_method", ""),
					"last_updated_at":         utils.GetStringFromMap(geolocMap, "last_updated_at", ""),
					"last_updated_source":     utils.GetStringFromMap(geolocMap, "last_updated_source", ""),
				}
				if licenseKey := utils.GetStringFromMap(geolocMap, "maxmind_license_key", ""); licenseKey != "" {
					if geolocSettings, ok := safSettings["geolocation"].(map[string]any); ok {
						geolocSettings["maxmind_license_key_masked"] = maskSecret(licenseKey)
					}
				}
			}

		}
		// Defaults when not in DB
		if _, ok := safSettings["email"]; !ok {
			safSettings["email"] = map[string]any{
				"provider": "", "smtp_host": "", "smtp_port": "", "smtp_user": "",
				"from_email": "", "from_name": "", "smtp_pass_set": false,
			}
		}
		if _, ok := safSettings["sms"]; !ok {
			safSettings["sms"] = map[string]any{
				"twilio_enabled": false, "twilio_account_sid": "", "twilio_from_number": "",
				"twilio_auth_token_set": false,
			}
		}
		if _, ok := safSettings["storage"]; !ok {
			safSettings["storage"] = map[string]any{
				"provider": "", "bucket": "", "region": "", "secret_access_key_set": false,
			}
		}
		if _, ok := safSettings["geolocation"]; !ok {
			safSettings["geolocation"] = map[string]any{
				"base_dir":     appdir.Base(),
				"db_path":      appdir.GeoLite2(),
				"download_url": "", "download_method": "",
			}
		}
	}

	return webutil.Response(c, fiber.StatusOK, "settings", safSettings)
}

// maskSecret shows only the last 4 characters of a secret, and nothing of a short one.
// Example: "abcd1234WXYZ" -> "…WXYZ"
func maskSecret(secret string) string {
	if len(secret) <= 8 {
		return "…"
	}
	return "…" + secret[len(secret)-4:]
}

func (h *SettingsHandler) RegisterRoutes(router fiber.Router) {
	admin := authz.Require(authz.ServerManage)
	router.Get("/", admin, h.Get)
	router.Put("/email", admin, h.UpdateEmail)
	router.Put("/sms", admin, h.UpdateSMS)
	router.Put("/storage", admin, h.UpdateStorage)
	router.Put("/geolocation", admin, h.UpdateGeolocation)
	router.Delete("/geolocation/maxmind-key", admin, h.DeleteGeolocationMaxMindKey)
	router.Post("/email/test", admin, h.TestEmail)
	router.Post("/sms/test", admin, h.TestSMS)
	router.Post("/storage/test", admin, h.TestStorage)
	router.Post("/geolocation/download", admin, h.DownloadGeoLite2)
}
