package api

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/sealing"
	"github.com/shurco/firmisto/pkg/netguard"
	"github.com/shurco/firmisto/pkg/utils"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var errTSAPassword = webutil.NewError(fiber.StatusBadRequest, webutil.CodeTSAPasswordRequired,
	"Enter the password: the saved one is only for the saved address and user name")

// UpdateTSARequest is the time service (RFC 3161) that the seals of documents get their time from.
type UpdateTSARequest struct {
	URL      string `json:"url"` // empty: no time service
	Username string `json:"username" validate:"required_with=Password"`
	Password string `json:"password"` // empty: the saved one, if address and user name stay the same
}

// GetTSA returns the time service
// @Summary Get the time service
// @Description The time service (RFC 3161) that gives the seals of documents their time. An empty url means that there is none
// @Tags settings
// @Produce json
// @Success 200 {object} map[string]any
// @Router /v1/server/settings/tsa [get]
func (h *SettingsHandler) GetTSA(c fiber.Ctx) error {
	saved, err := h.settingQueries.GetGlobalSetting(c.Context(), sealing.TSASetting)
	// Without a setting there is no service. A password that cannot be read has to be entered again.
	if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, queries.ErrSecretUnreadable) {
		return queryFailure(c, err, "Settings not found", "Failed to load settings")
	}
	return webutil.Response(c, fiber.StatusOK, "tsa_settings", map[string]any{
		"url":          utils.GetStringFromMap(saved, "url", ""),
		"username":     utils.GetStringFromMap(saved, "username", ""),
		"has_password": utils.GetStringFromMap(saved, "tsa_password", "") != "",
	})
}

// UpdateTSA saves the time service
// @Summary Update the time service
// @Description Replaces the time service. An empty url removes it with its password. 400 tsa_password_required if the address or the user name changes without the password
// @Tags settings
// @Accept json
// @Produce json
// @Param body body UpdateTSARequest true "Time service"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Router /v1/server/settings/tsa [put]
func (h *SettingsHandler) UpdateTSA(c fiber.Ctx) error {
	var req UpdateTSARequest
	if err := webutil.BindJSON(c, &req, func() {
		req.URL, req.Username = strings.TrimSpace(req.URL), strings.TrimSpace(req.Username)
	}); err != nil {
		return err
	}
	if req.URL == "" {
		req = UpdateTSARequest{}
	} else if err := netguard.CheckURL(c.Context(), req.URL, netguard.Internal); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	patch := map[string]any{"url": req.URL, "username": req.Username}
	keepsPassword := req.Password == "" && req.Username != "" // without a user name there is no password
	if !keepsPassword {
		patch["tsa_password"] = req.Password
	}
	_, err := h.settingQueries.PatchGlobalSettingIf(c.Context(), sealing.TSASetting, patch, sealing.TSASetting, func(saved map[string]any, hasSecret bool) error {
		same := req.URL == utils.GetStringFromMap(saved, "url", "") && req.Username == utils.GetStringFromMap(saved, "username", "")
		if hasSecret && keepsPassword && !same {
			return errTSAPassword
		}
		return nil
	})
	if errors.Is(err, errTSAPassword) {
		return errTSAPassword
	}
	if err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to save settings")
	}

	log.Info().Bool("enabled", req.URL != "").Msg("Time service settings updated in database")
	return webutil.Response(c, fiber.StatusOK, "tsa_settings", map[string]any{"status": "updated"})
}
