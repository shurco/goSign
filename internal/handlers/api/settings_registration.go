package api

import (
	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// RegistrationSettings tell who may sign up without an invitation.
type RegistrationSettings struct {
	Mode string `json:"mode" validate:"required,oneof=invite open"` // invite: nobody; open: anybody
}

// GetRegistration returns who may sign up
// @Summary Get registration settings
// @Description invite: a new person needs an invitation, which is the default. open: anybody can sign up
// @Tags settings
// @Produce json
// @Success 200 {object} RegistrationSettings
// @Failure 403 {object} map[string]any
// @Router /v1/server/settings/registration [get]
func (h *SettingsHandler) GetRegistration(c fiber.Ctx) error {
	mode, err := h.settingQueries.Registration(c.Context())
	if err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to load settings")
	}
	return webutil.Response(c, fiber.StatusOK, "registration_settings", &RegistrationSettings{Mode: mode})
}

// UpdateRegistration changes who may sign up
// @Summary Update registration settings
// @Description open lets anybody sign up, which needs working email; invite closes that again
// @Tags settings
// @Accept json
// @Produce json
// @Param body body RegistrationSettings true "Who may sign up"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Router /v1/server/settings/registration [put]
func (h *SettingsHandler) UpdateRegistration(c fiber.Ctx) error {
	var req RegistrationSettings
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	if _, err := h.settingQueries.PatchGlobalSetting(c.Context(), queries.RegistrationSetting, map[string]any{"mode": req.Mode}, queries.RegistrationSetting); err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to save settings")
	}
	log.Info().Str("user_id", authz.From(c).UserID).Str("mode", req.Mode).Msg("Registration settings updated")
	return webutil.Response(c, fiber.StatusOK, "registration_settings", map[string]any{"status": "updated"})
}
