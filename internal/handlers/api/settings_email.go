package api

import (
	"errors"
	"maps"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// UpdateEmailRequest request body for updating email settings
type UpdateEmailRequest struct {
	Provider string `json:"provider"`

	SMTPHost string `json:"smtp_host"`
	SMTPPort string `json:"smtp_port"`
	SMTPUser string `json:"smtp_user"`
	SMTPPass string `json:"smtp_pass,omitempty"` // optional - only if changing
	SMTPTLS  string `json:"smtp_tls"`            // starttls, tls or none
	SMTPAuth string `json:"smtp_auth"`           // auto, plain, login or none, which deletes the password

	FromEmail string `json:"from_email"`
	FromName  string `json:"from_name"`
}

// patch returns the fields of the setting that the request changes: the other fields stay.
func (req UpdateEmailRequest) patch() map[string]any {
	patch := map[string]any{}
	for name, value := range map[string]string{
		"provider":  req.Provider,
		"smtp_host": req.SMTPHost, "smtp_port": req.SMTPPort, "smtp_user": req.SMTPUser,
		"smtp_tls": req.SMTPTLS, "smtp_auth": req.SMTPAuth,
		"from_email": req.FromEmail, "from_name": req.FromName,
	} {
		if value = strings.TrimSpace(value); value != "" {
			patch[name] = value
		}
	}
	switch {
	case patch["smtp_auth"] == mail.AuthNone:
		patch["smtp_pass"] = ""
	case strings.TrimSpace(req.SMTPPass) != "":
		patch["smtp_pass"] = req.SMTPPass
	}
	return patch
}

// checkEmailPatch refuses settings that cannot work, and to take the saved password along to
// another server: whoever changes the server could read it there.
func checkEmailPatch(saved, patch map[string]any, hasPassword bool) error {
	merged := map[string]any{}
	maps.Copy(merged, saved)
	maps.Copy(merged, patch)
	next := mail.SMTPFromSettings(merged)
	if err := next.Validate(); err != nil && !errors.Is(err, mail.ErrIncomplete) {
		return smtpRefusal(err)
	}

	_, passwordChanges := patch["smtp_pass"]
	if hasPassword && !passwordChanges && !next.SameServer(mail.SMTPFromSettings(saved)) {
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodeSMTPPasswordRequired,
			"The saved password is only for the saved server and port: enter the password again")
	}
	return nil
}

// UpdateEmail updates email settings (global settings in DB)
// @Summary Update email settings
// @Description Updates email/SMTP configuration (global settings)
// @Tags settings
// @Accept json
// @Produce json
// @Param body body UpdateEmailRequest true "Email settings"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Router /v1/server/settings/email [put]
func (h *SettingsHandler) UpdateEmail(c fiber.Ctx) error {
	var req UpdateEmailRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	patch := req.patch()
	// Save to database
	_, err := h.settingQueries.PatchGlobalSettingIf(c.Context(), "smtp", patch, "email", func(saved map[string]any, hasPassword bool) error {
		return checkEmailPatch(saved, patch, hasPassword)
	})
	if _, refused := errors.AsType[*fiber.Error](err); refused {
		return err
	}
	if err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to save settings")
	}

	log.Info().Msg("Email settings updated in database")

	return webutil.Response(c, fiber.StatusOK, "email_settings", map[string]any{
		"status": "updated",
	})
}
