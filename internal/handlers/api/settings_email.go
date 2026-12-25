package api

import (
	"context"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/models"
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

	Host     string `json:"host"`
	Port     any    `json:"port"` // number or string from UI
	Username string `json:"username"`
	Password string `json:"password,omitempty"` // optional - only if changing

	FromEmail string `json:"from_email"`
	FromName  string `json:"from_name"`
}

// UpdateEmail updates email settings (global settings in DB)
// @Summary Update email settings
// @Description Updates email/SMTP configuration (global settings)
// @Tags settings
// @Accept json
// @Produce json
// @Param body body UpdateEmailRequest true "Email settings"
// @Success 200 {object} map[string]any
// @Router /v1/server/settings/email [put]
func (h *SettingsHandler) UpdateEmail(c fiber.Ctx) error {
	var req UpdateEmailRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	// Get current SMTP settings
	currentSettings, err := h.settingQueries.GetGlobalSetting(c.Context(), "smtp")
	if err != nil {
		currentSettings = make(map[string]any)
	}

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

	// Update settings map
	if req.Provider != "" {
		currentSettings["provider"] = req.Provider
	} else if currentSettings["provider"] == nil {
		currentSettings["provider"] = "smtp"
	}

	if strings.TrimSpace(req.SMTPHost) != "" {
		currentSettings["smtp_host"] = strings.TrimSpace(req.SMTPHost)
	}
	if strings.TrimSpace(req.SMTPPort) != "" {
		currentSettings["smtp_port"] = strings.TrimSpace(req.SMTPPort)
	}
	if strings.TrimSpace(req.SMTPUser) != "" {
		currentSettings["smtp_user"] = strings.TrimSpace(req.SMTPUser)
	}
	// Only overwrite password if provided
	if strings.TrimSpace(req.SMTPPass) != "" {
		currentSettings["smtp_pass"] = req.SMTPPass
	}
	if strings.TrimSpace(req.FromEmail) != "" {
		currentSettings["from_email"] = strings.TrimSpace(req.FromEmail)
	}
	if strings.TrimSpace(req.FromName) != "" {
		currentSettings["from_name"] = strings.TrimSpace(req.FromName)
	}

	// Save to database
	if err := h.settingQueries.UpdateGlobalSetting(c.Context(), "smtp", currentSettings, "email"); err != nil {
		log.Error().Err(err).Msg("Failed to save email settings to database")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to save settings", nil)
	}

	// Update provider instance
	if h.notificationSvc != nil {
		provider := utils.GetStringFromMap(currentSettings, "provider", "smtp")
		if provider == "smtp" {
			var port int
			portStr := utils.GetStringFromMap(currentSettings, "smtp_port", "1025")
			_, _ = fmt.Sscanf(portStr, "%d", &port)
			if port == 0 {
				port = 1025
			}
			h.notificationSvc.RegisterProvider(notification.NewEmailProvider(notification.SMTPConfig{
				Host:      utils.GetStringFromMap(currentSettings, "smtp_host", ""),
				Port:      port,
				User:      utils.GetStringFromMap(currentSettings, "smtp_user", ""),
				Password:  utils.GetStringFromMap(currentSettings, "smtp_pass", ""),
				FromEmail: utils.GetStringFromMap(currentSettings, "from_email", ""),
				FromName:  utils.GetStringFromMap(currentSettings, "from_name", ""),
			}))
		}
	}

	log.Info().Msg("Email settings updated in database")

	return webutil.Response(c, fiber.StatusOK, "email_settings", map[string]any{
		"status": "updated",
	})
}

// TestEmailRequest request body for testing email
type TestEmailRequest struct {
	Provider  string `json:"provider"`
	SMTPHost  string `json:"smtp_host" validate:"required"`
	SMTPPort  string `json:"smtp_port" validate:"required"`
	SMTPUser  string `json:"smtp_user" validate:"required"`
	SMTPPass  string `json:"smtp_pass" validate:"required"`
	FromEmail string `json:"from_email" validate:"required,email"`
	FromName  string `json:"from_name"`
	ToEmail   string `json:"to_email" validate:"required,email"`
}

// TestEmail sends test email to verify SMTP settings
// @Summary Test email settings
// @Description Sends a test email to verify SMTP configuration
// @Tags settings
// @Accept json
// @Produce json
// @Param body body TestEmailRequest true "Email settings to test"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Router /v1/server/settings/email/test [post]
func (h *SettingsHandler) TestEmail(c fiber.Ctx) error {
	var req TestEmailRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	// Create temporary email provider with test settings
	smtpConfig := notification.SMTPConfig{
		Host:      req.SMTPHost,
		Port:      0, // Will be parsed from string
		User:      req.SMTPUser,
		Password:  req.SMTPPass,
		FromEmail: req.FromEmail,
		FromName:  req.FromName,
	}

	// Parse port
	var port int
	if _, err := fmt.Sscanf(req.SMTPPort, "%d", &port); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid SMTP port", nil)
	}
	smtpConfig.Port = port

	provider := notification.NewEmailProvider(smtpConfig)

	// Create test notification
	testNotification := &models.Notification{
		Type:      models.NotificationTypeEmail,
		Recipient: req.ToEmail,
		Subject:   "goSign Test Email",
		Body:      "This is a test email from goSign. If you received this, your SMTP settings are configured correctly.",
	}

	// Try to send
	ctx := context.Background()
	if err := provider.Send(ctx, testNotification); err != nil {
		log.Error().Err(err).Msg("Failed to send test email")
		return webutil.Response(c, fiber.StatusBadRequest, "Failed to send test email", map[string]any{
			"error": err.Error(),
		})
	}

	log.Info().Str("to", req.ToEmail).Msg("Test email sent successfully")

	return webutil.Response(c, fiber.StatusOK, "test_email", map[string]any{
		"status":  "success",
		"message": "Test email sent successfully",
		"to":      req.ToEmail,
	})
}
