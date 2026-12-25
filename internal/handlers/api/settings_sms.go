package api

import (
	"strings"

	"github.com/gofiber/fiber/v3"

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

// UpdateSMS changes the SMS settings of the server
// @Summary Update SMS settings
// @Description Updates the Twilio settings of the server. A field that is missing or empty keeps its value. The token is write-only
// @Tags settings
// @Accept json
// @Produce json
// @Param body body UpdateSMSRequest true "SMS settings"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/server/settings/sms [put]
func (h *SettingsHandler) UpdateSMS(c fiber.Ctx) error {
	var req UpdateSMSRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	// Only what the request has: the other fields stay
	patch := map[string]any{"twilio_enabled": req.TwilioEnabled}
	if strings.TrimSpace(req.TwilioAccountSID) != "" {
		patch["twilio_account_sid"] = strings.TrimSpace(req.TwilioAccountSID)
	}
	if strings.TrimSpace(req.TwilioFromNumber) != "" {
		patch["twilio_from_number"] = strings.TrimSpace(req.TwilioFromNumber)
	}
	// Only overwrite token if provided
	if strings.TrimSpace(req.TwilioAuthToken) != "" {
		patch["twilio_auth_token"] = req.TwilioAuthToken
	}

	// Save to database
	stored, err := h.settingQueries.PatchGlobalSetting(c.Context(), "sms", patch, "sms")
	if err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to save settings")
	}

	// Update provider instance
	if h.notificationSvc != nil {
		h.notificationSvc.RegisterProvider(notification.NewSMSProvider(notification.TwilioConfig{
			AccountSID: utils.GetStringFromMap(stored, "twilio_account_sid", ""),
			AuthToken:  utils.GetStringFromMap(stored, "twilio_auth_token", ""),
			FromNumber: utils.GetStringFromMap(stored, "twilio_from_number", ""),
			Enabled:    utils.GetBoolFromMap(stored, "twilio_enabled", false),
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

// TestSMS sends a test message with the saved SMS settings
// @Summary Test SMS settings
// @Description Sends a test message to a phone number. Answers 400 if SMS is not configured or Twilio refuses the message
// @Tags settings
// @Accept json
// @Produce json
// @Param body body TestSMSRequest true "The phone number and an optional text"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Router /v1/server/settings/sms/test [post]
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
