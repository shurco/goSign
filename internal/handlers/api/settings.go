package api

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/queries"
	workerv1 "github.com/shurco/firmisto/internal/rpc/workerv1"
	"github.com/shurco/firmisto/pkg/appdir"
	"github.com/shurco/firmisto/pkg/utils"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// SettingsHandler handles the settings of the whole server.
// GeoLite2 operations (download, refresh) are delegated to the worker via
// gRPC; the server process never touches the database file itself.
type SettingsHandler struct {
	worker         workerv1.WorkerServiceClient
	settingQueries *queries.SettingQueries
	userQueries    *queries.UserQueries
}

// NewSettingsHandler creates new handler; worker may be nil (GeoLite2
// download endpoints respond 503 until workers are reachable).
func NewSettingsHandler(worker workerv1.WorkerServiceClient, settingQueries *queries.SettingQueries, userQueries *queries.UserQueries) *SettingsHandler {
	return &SettingsHandler{
		worker:         worker,
		settingQueries: settingQueries,
		userQueries:    userQueries,
	}
}

// putGiven adds to the patch the fields that a request has, also the empty ones: an empty value
// clears the field. A secret never goes this way, an empty one keeps the saved secret.
func putGiven(patch map[string]any, fields map[string]*string) {
	for name, value := range fields {
		if value != nil {
			patch[name] = strings.TrimSpace(*value)
		}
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
				config := mail.SMTPFromSettings(smtpMap)
				safSettings["email"] = map[string]any{
					"provider":   utils.GetStringFromMap(smtpMap, "provider", ""),
					"smtp_host":  utils.GetStringFromMap(smtpMap, "smtp_host", ""),
					"smtp_port":  utils.GetStringFromMap(smtpMap, "smtp_port", ""),
					"smtp_user":  utils.GetStringFromMap(smtpMap, "smtp_user", ""),
					"smtp_tls":   config.TLS,
					"smtp_auth":  config.Auth,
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

			// Storage settings (local path is fixed ./lc_files, not exposed)
			if storageMap, ok := globalSettings["storage"]; ok {
				safSettings["storage"] = map[string]any{
					"provider": utils.GetStringFromMap(storageMap, "provider", ""),
					"bucket":   utils.GetStringFromMap(storageMap, "bucket", ""),
					"region":   utils.GetStringFromMap(storageMap, "region", ""),
					"endpoint": utils.GetStringFromMap(storageMap, "endpoint", ""),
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
			}

		}
		// Defaults when not in DB
		if _, ok := safSettings["email"]; !ok {
			safSettings["email"] = map[string]any{
				"provider": "", "smtp_host": "", "smtp_port": "", "smtp_user": "",
				"smtp_tls": mail.TLSStart, "smtp_auth": mail.AuthPlain,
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
				"provider": "", "bucket": "", "region": "", "endpoint": "", "secret_access_key_set": false,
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

func (h *SettingsHandler) RegisterRoutes(router fiber.Router) {
	admin := authz.Require(authz.ServerManage)
	router.Get("/", admin, h.Get)
	router.Get("/registration", admin, h.GetRegistration)
	router.Put("/registration", admin, h.UpdateRegistration)
	router.Get("/oidc", admin, h.GetOIDC)
	router.Put("/oidc", admin, h.UpdateOIDC)
	router.Post("/oidc/test", admin, h.TestOIDC)
	router.Put("/email", admin, h.UpdateEmail)
	router.Put("/sms", admin, h.UpdateSMS)
	router.Put("/storage", admin, h.UpdateStorage)
	router.Put("/geolocation", admin, h.UpdateGeolocation)
	router.Get("/tsa", admin, h.GetTSA)
	router.Put("/tsa", admin, h.UpdateTSA)
	router.Delete("/geolocation/maxmind-key", admin, h.DeleteGeolocationMaxMindKey)
	router.Post("/email/test", admin, h.TestEmail)
	router.Post("/sms/test", admin, h.TestSMS)
	router.Post("/storage/test", admin, h.TestStorage)
	router.Post("/geolocation/download", admin, h.DownloadGeoLite2)
}
