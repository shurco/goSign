package api

import (
	"errors"
	"maps"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// UpdateEmailRequest request body for updating email settings
type UpdateEmailRequest struct {
	Provider string `json:"provider"`

	SMTPHost *string `json:"smtp_host"` // empty: none
	SMTPPort string  `json:"smtp_port"`
	SMTPUser *string `json:"smtp_user"`           // empty: none
	SMTPPass string  `json:"smtp_pass,omitempty"` // optional - only if changing
	SMTPTLS  string  `json:"smtp_tls"`            // starttls, tls or none
	SMTPAuth string  `json:"smtp_auth"`           // auto, plain, login or none, which deletes the password

	FromEmail *string `json:"from_email"` // empty: none
	FromName  *string `json:"from_name"`  // empty: none
}

// patch returns the fields of the setting that the request changes: the other fields stay. The
// port, the encryption and the sign-in cannot be empty, so an empty one keeps the saved value.
func (req UpdateEmailRequest) patch() map[string]any {
	patch := map[string]any{}
	for name, value := range map[string]string{
		"provider":  req.Provider,
		"smtp_port": req.SMTPPort,
		"smtp_tls":  req.SMTPTLS, "smtp_auth": req.SMTPAuth,
	} {
		if value = strings.TrimSpace(value); value != "" {
			patch[name] = value
		}
	}
	putGiven(patch, map[string]*string{
		"smtp_host": req.SMTPHost, "smtp_user": req.SMTPUser,
		"from_email": req.FromEmail, "from_name": req.FromName,
	})
	switch {
	case patch["smtp_auth"] == mail.AuthNone:
		patch["smtp_pass"] = ""
	case strings.TrimSpace(req.SMTPPass) != "":
		patch["smtp_pass"] = req.SMTPPass
	}
	return patch
}

// checkEmailPatch refuses settings that cannot work, and to take the saved password along to
// another server: whoever changes the server could read it there. Without a server it goes nowhere,
// and the next server is another one again.
func checkEmailPatch(saved, patch map[string]any, hasPassword bool) error {
	merged := map[string]any{}
	maps.Copy(merged, saved)
	maps.Copy(merged, patch)
	next := mail.SMTPFromSettings(merged)
	if err := next.Validate(); err != nil && !errors.Is(err, mail.ErrIncomplete) {
		return smtpRefusal(err)
	}

	_, passwordChanges := patch["smtp_pass"]
	if hasPassword && !passwordChanges && next.Host != "" && !next.SameServer(mail.SMTPFromSettings(saved)) {
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodeSMTPPasswordRequired,
			"The saved password is only for the saved server and port: enter the password again")
	}
	return nil
}

// UpdateEmail updates email settings (global settings in DB)
// @Summary Update email settings
// @Description Updates email/SMTP configuration (global settings). A field that is missing keeps its value. An empty server, user, sender address or sender name clears it. An empty password keeps the saved one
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
