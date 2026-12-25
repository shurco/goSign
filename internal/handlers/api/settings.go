package api

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/queries"
	workerv1 "github.com/shurco/gosign/internal/rpc/workerv1"
	"github.com/shurco/gosign/pkg/appdir"
	"github.com/shurco/gosign/pkg/notification"
	"github.com/shurco/gosign/pkg/utils"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// SettingsHandler handles requests to settings.
// GeoLite2 operations (download, refresh) are delegated to the worker via
// gRPC; the server process never touches the database file itself.
type SettingsHandler struct {
	notificationSvc *notification.Service
	brandQueries    *queries.BrandQueries
	worker          workerv1.WorkerServiceClient
	settingQueries  *queries.SettingQueries
}

// NewSettingsHandler creates new handler; worker may be nil (GeoLite2
// download endpoints respond 503 until workers are reachable).
func NewSettingsHandler(notificationSvc *notification.Service, brandQueries *queries.BrandQueries, worker workerv1.WorkerServiceClient, settingQueries *queries.SettingQueries) *SettingsHandler {
	return &SettingsHandler{
		notificationSvc: notificationSvc,
		brandQueries:    brandQueries,
		worker:          worker,
		settingQueries:  settingQueries,
	}
}

// Get returns current settings
// @Summary Get settings
// @Description Returns current application settings (global settings from DB, branding of the organization)
// @Tags settings
// @Produce json
// @Success 200 {object} map[string]any
// @Router /api/settings [get]
func (h *SettingsHandler) Get(c fiber.Ctx) error {
	safSettings := make(map[string]any)

	// Get global settings from database (SMTP, SMS, Storage, Geolocation)
	if h.settingQueries != nil {
		globalSettings, err := h.settingQueries.GetAllGlobalSettings(c.Context())
		if err != nil {
			log.Warn().Err(err).Msg("Failed to load global settings from database, using config fallback")
		}
		if err == nil && len(globalSettings) > 0 {
			// Email/SMTP settings
			if smtpMap, ok := globalSettings["smtp"]; ok {
				safSettings["email"] = map[string]any{
					"provider":   utils.GetStringFromMap(smtpMap, "provider", ""),
					"smtp_host":  utils.GetStringFromMap(smtpMap, "smtp_host", ""),
					"smtp_port":  utils.GetStringFromMap(smtpMap, "smtp_port", ""),
					"smtp_user":  utils.GetStringFromMap(smtpMap, "smtp_user", ""),
					"from_email": utils.GetStringFromMap(smtpMap, "from_email", ""),
					"from_name":  utils.GetStringFromMap(smtpMap, "from_name", ""),
					// hide smtp_pass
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
					// hide access_key_id and secret_access_key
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
						geolocSettings["maxmind_license_key_masked"] = maskSecretFirstLast4(licenseKey)
					}
				}
			}

		}
		// Defaults when not in DB
		if _, ok := safSettings["email"]; !ok {
			safSettings["email"] = map[string]any{
				"provider": "", "smtp_host": "", "smtp_port": "", "smtp_user": "",
				"from_email": "", "from_name": "",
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
				"provider": "", "bucket": "", "region": "",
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

	// Branding of the organization
	if h.brandQueries != nil {
		if branding, err := h.brandQueries.GetBrand(c.Context(), authz.From(c).OrgID); err == nil && branding != nil {
			safSettings["branding"] = branding
		}
	}

	return webutil.Response(c, fiber.StatusOK, "settings", safSettings)
}

// maskSecretFirstLast4 returns the first 4 and last 4 characters of a secret.
// Example: "abcd1234WXYZ" -> "abcd…WXYZ"
func maskSecretFirstLast4(secret string) string {
	secret = strings.TrimSpace(secret)
	if len(secret) == 0 {
		return ""
	}
	if len(secret) <= 8 {
		return strings.Repeat("*", len(secret))
	}
	return secret[:4] + "…" + secret[len(secret)-4:]
}

func (h *SettingsHandler) RegisterRoutes(router fiber.Router) {
	// Per route: the /settings group is shared with handlers open to every user.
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
