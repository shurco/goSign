package api

import (
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// I18nHandler handles i18n-related API requests
type I18nHandler struct{}

// NewI18nHandler creates a new i18n handler
func NewI18nHandler() *I18nHandler {
	return &I18nHandler{}
}

// AvailableLocales represents available locales
type AvailableLocales struct {
	UILocales      map[string]string `json:"ui_locales"`      // 7 UI languages
	SigningLocales map[string]string `json:"signing_locales"` // 14 signing languages
}

// GetLocales returns available locales
// @Summary Get available locales
// @Description Returns list of available UI and signing portal locales
// @Tags i18n
// @Produce json
// @Success 200 {object} AvailableLocales
// @Router /v1/settings/i18n/locales [get]
func (h *I18nHandler) GetLocales(c fiber.Ctx) error {
	uiLocales := map[string]string{
		"en": "English",
		"ru": "Русский",
		"es": "Español",
		"fr": "Français",
		"de": "Deutsch",
		"it": "Italiano",
		"pt": "Português",
	}

	signingLocales := map[string]string{
		"en": "English",
		"ru": "Русский",
		"es": "Español",
		"fr": "Français",
		"de": "Deutsch",
		"it": "Italiano",
		"pt": "Português",
		"zh": "中文",
		"ja": "日本語",
		"ko": "한국어",
		"ar": "العربية",
		"hi": "हिन्दी",
		"pl": "Polski",
		"nl": "Nederlands",
	}

	return webutil.Response(c, fiber.StatusOK, "Locales retrieved successfully", AvailableLocales{
		UILocales:      uiLocales,
		SigningLocales: signingLocales,
	})
}

// RegisterRoutes registers i18n routes
func (h *I18nHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/locales", authz.Require(authz.OrgRead), h.GetLocales)
}
