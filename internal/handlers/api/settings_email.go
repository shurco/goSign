package api

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/pkg/notification"
	"github.com/shurco/gosign/pkg/utils"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// UpdateEmailRequest request body for updating email settings
type UpdateEmailRequest struct {
	// Accept both old and UI-friendly shapes.
	Provider string `json:"provider"`

	SMTPHost string `json:"smtp_host"`
	SMTPPort string `json:"smtp_port"`
	SMTPUser string `json:"smtp_user"`
	SMTPPass string `json:"smtp_pass,omitempty"` // optional - only if changing
	SMTPTLS  string `json:"smtp_tls"`            // starttls, tls or none
	SMTPAuth string `json:"smtp_auth"`           // auto, plain, login or none, which deletes the password

	Host     string `json:"host"`
	Port     any    `json:"port"` // number or string from UI
	Username string `json:"username"`
	Password string `json:"password,omitempty"` // optional - only if changing

	FromEmail string `json:"from_email"`
	FromName  string `json:"from_name"`
}

// patch returns the fields of the setting that the request changes: the other fields stay.
func (req UpdateEmailRequest) patch() map[string]any {
	// Normalize payload from UI
	if req.SMTPHost == "" && req.Host != "" {
		req.SMTPHost = req.Host
	}
	if req.SMTPUser == "" && req.Username != "" {
		req.SMTPUser = req.Username
	}
	if req.SMTPPass == "" && req.Password != "" {
		req.SMTPPass = req.Password
	}
	if req.SMTPPort == "" && req.Port != nil {
		req.SMTPPort = fmt.Sprint(req.Port)
	}

	patch := map[string]any{}
	if req.Provider != "" {
		patch["provider"] = req.Provider
	}
	if strings.TrimSpace(req.SMTPHost) != "" {
		patch["smtp_host"] = strings.TrimSpace(req.SMTPHost)
	}
	if strings.TrimSpace(req.SMTPPort) != "" {
		patch["smtp_port"] = strings.TrimSpace(req.SMTPPort)
	}
	if strings.TrimSpace(req.SMTPUser) != "" {
		patch["smtp_user"] = strings.TrimSpace(req.SMTPUser)
	}
	// Only overwrite password if provided
	if strings.TrimSpace(req.SMTPPass) != "" {
		patch["smtp_pass"] = req.SMTPPass
	}
	if strings.TrimSpace(req.FromEmail) != "" {
		patch["from_email"] = strings.TrimSpace(req.FromEmail)
	}
	if strings.TrimSpace(req.FromName) != "" {
		patch["from_name"] = strings.TrimSpace(req.FromName)
	}
	if req.SMTPTLS != "" {
		patch["smtp_tls"] = req.SMTPTLS
	}
	if req.SMTPAuth != "" {
		patch["smtp_auth"] = req.SMTPAuth
	}
	if req.SMTPAuth == mail.AuthNone {
		patch["smtp_pass"] = ""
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
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	patch := req.patch()
	// Save to database
	stored, err := h.settingQueries.PatchGlobalSettingIf(c.Context(), "smtp", patch, "email", func(saved map[string]any, hasPassword bool) error {
		return checkEmailPatch(saved, patch, hasPassword)
	})
	if _, refused := errors.AsType[*fiber.Error](err); refused {
		return err
	}
	if err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to save settings")
	}

	// Update provider instance
	if h.notificationSvc != nil && utils.GetStringFromMap(stored, "provider", "smtp") == "smtp" {
		h.notificationSvc.RegisterProvider(notification.NewEmailProvider(mail.SMTPFromSettings(stored)))
	}

	log.Info().Msg("Email settings updated in database")

	return webutil.Response(c, fiber.StatusOK, "email_settings", map[string]any{
		"status": "updated",
	})
}
