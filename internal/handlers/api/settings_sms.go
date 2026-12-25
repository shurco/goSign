package api

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/notification"
	"github.com/shurco/gosign/pkg/utils"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

type UpdateSMSRequest struct {
	TwilioEnabled    bool   `json:"twilio_enabled"`
	TwilioAccountSID string `json:"twilio_account_sid,omitempty"`
	TwilioAuthToken  string `json:"twilio_auth_token,omitempty"` // write-only
	TwilioFromNumber string `json:"twilio_from_number,omitempty"`
}

func (h *SettingsHandler) UpdateSMS(c fiber.Ctx) error {
	var req UpdateSMSRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	// Get current SMS settings
	currentSettings, err := h.settingQueries.GetGlobalSetting(c.Context(), "sms")
	if err != nil {
		currentSettings = make(map[string]any)
	}

	// Update settings
	currentSettings["twilio_enabled"] = req.TwilioEnabled

	if strings.TrimSpace(req.TwilioAccountSID) != "" {
		currentSettings["twilio_account_sid"] = strings.TrimSpace(req.TwilioAccountSID)
	}
	if strings.TrimSpace(req.TwilioFromNumber) != "" {
		currentSettings["twilio_from_number"] = strings.TrimSpace(req.TwilioFromNumber)
	}
	// Only overwrite token if provided
	if strings.TrimSpace(req.TwilioAuthToken) != "" {
		currentSettings["twilio_auth_token"] = req.TwilioAuthToken
	}

	// Save to database
	if err := h.settingQueries.UpdateGlobalSetting(c.Context(), "sms", currentSettings, "sms"); err != nil {
		log.Error().Err(err).Msg("Failed to save SMS settings to database")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to save settings", nil)
	}

	// Update provider instance
	if h.notificationSvc != nil {
		h.notificationSvc.RegisterProvider(notification.NewSMSProvider(notification.TwilioConfig{
			AccountSID: utils.GetStringFromMap(currentSettings, "twilio_account_sid", ""),
			AuthToken:  utils.GetStringFromMap(currentSettings, "twilio_auth_token", ""),
			FromNumber: utils.GetStringFromMap(currentSettings, "twilio_from_number", ""),
			Enabled:    utils.GetBoolFromMap(currentSettings, "twilio_enabled", false),
		}))
	}

	return webutil.Response(c, fiber.StatusOK, "sms_settings", map[string]any{
		"status": "updated",
	})
}

type TestSMSRequest struct {
	ToPhone string `json:"to_phone" validate:"required"`
	Message string `json:"message,omitempty"`
}

func (h *SettingsHandler) TestSMS(c fiber.Ctx) error {
	var req TestSMSRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}
	if err := webutil.ValidateStruct(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, err.Error(), nil)
	}
	if h.notificationSvc == nil || !h.notificationSvc.CanSend(models.NotificationTypeSMS) {
		return webutil.Response(c, fiber.StatusBadRequest, "SMS provider is not configured", nil)
	}
	body := strings.TrimSpace(req.Message)
	if body == "" {
		body = "goSign test SMS"
	}
	n := &models.Notification{
		Type:      models.NotificationTypeSMS,
		Recipient: strings.TrimSpace(req.ToPhone),
		Body:      body,
		Context:   map[string]any{},
	}
	if err := h.notificationSvc.Send(n); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Failed to send test SMS", map[string]any{"error": err.Error()})
	}
	return webutil.Response(c, fiber.StatusOK, "test_sms", map[string]any{"status": "success"})
}

// (maskSecret removed: SID isn't secret; token is write-only)
