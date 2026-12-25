package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// testEmailTimeout is how long the administrator waits for the answer of the mail server.
const testEmailTimeout = 30 * time.Second

// TestEmailRequest request body for testing email
type TestEmailRequest struct {
	SMTPHost  string `json:"smtp_host"`
	SMTPPort  string `json:"smtp_port"`
	SMTPUser  string `json:"smtp_user"`
	SMTPPass  string `json:"smtp_pass"` // empty: the saved one, if the server is the saved one too
	SMTPTLS   string `json:"smtp_tls"`
	SMTPAuth  string `json:"smtp_auth"`
	FromEmail string `json:"from_email"`
	FromName  string `json:"from_name"`
	ToEmail   string `json:"to_email"` // empty: the address of the administrator
}

// TestEmail sends test email to verify SMTP settings
// @Summary Test email settings
// @Description Sends an email with the settings of the request and saves nothing. The answer 502 has the stage of the failure (connect, tls, login, send) and the answer of the mail server.
// @Tags settings
// @Accept json
// @Produce json
// @Param body body TestEmailRequest true "Email settings to test"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 502 {object} map[string]any
// @Router /v1/server/settings/email/test [post]
func (h *SettingsHandler) TestEmail(c fiber.Ctx) error {
	var req TestEmailRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	config, err := h.testConfig(c.Context(), req)
	if err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to load settings")
	}
	to := strings.TrimSpace(req.ToEmail)
	if to == "" {
		admin, err := h.userQueries.GetUserByID(c.Context(), authz.From(c).UserID)
		if err != nil {
			return queryFailure(c, err, "User not found", "Failed to get user")
		}
		to = admin.Email
	}

	ctx, cancel := context.WithTimeout(c.Context(), testEmailTimeout)
	defer cancel()
	err = config.Send(ctx, mail.Message{
		To:      to,
		Subject: "goSign Test Email",
		Text:    "This is a test email from goSign. If you received this, your SMTP settings are configured correctly.",
	})
	if failure, ok := errors.AsType[*mail.Error](err); ok {
		if failure.Stage == mail.StageSettings {
			return smtpRefusal(failure.Unwrap())
		}
		log.Warn().Err(failure).Msg("Failed to send test email")
		return c.Status(fiber.StatusBadGateway).JSON(webutil.HTTPResponse{
			Message: "Failed to send test email",
			Code:    webutil.CodeSMTPFailed,
			Data:    map[string]any{"stage": failure.Stage, "error": failure.Answer},
		})
	}
	return webutil.Response(c, fiber.StatusOK, "test_email", map[string]any{"to": to})
}

// testConfig is the config of the form. The saved password belongs to the saved server: with
// another one in the form it would tell the password to that server. The encryption does not
// matter for that, because no config sends a password without it.
func (h *SettingsHandler) testConfig(ctx context.Context, req TestEmailRequest) (mail.SMTPConfig, error) {
	config := mail.SMTPFromSettings(map[string]any{
		"smtp_host":  strings.TrimSpace(req.SMTPHost),
		"smtp_port":  strings.TrimSpace(req.SMTPPort),
		"smtp_user":  strings.TrimSpace(req.SMTPUser),
		"smtp_pass":  req.SMTPPass,
		"smtp_tls":   req.SMTPTLS,
		"smtp_auth":  req.SMTPAuth,
		"from_email": strings.TrimSpace(req.FromEmail),
		"from_name":  strings.TrimSpace(req.FromName),
	})
	if config.Password != "" || config.Auth == mail.AuthNone {
		return config, nil
	}

	settings, err := h.settingQueries.GetAllGlobalSettings(ctx)
	if err != nil {
		return mail.SMTPConfig{}, err
	}
	saved := mail.SMTPFromSettings(settings["smtp"])
	if strings.EqualFold(config.Host, saved.Host) && config.Port == saved.Port {
		config.Password = saved.Password
	}
	return config, nil
}

// smtpRefusal is the answer to settings that cannot work.
func smtpRefusal(err error) error {
	if errors.Is(err, mail.ErrAuthInsecure) {
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodeSMTPAuthInsecure, err.Error())
	}
	return fiber.NewError(fiber.StatusBadRequest, err.Error())
}
