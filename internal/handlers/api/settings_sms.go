package api

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/sms"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

type UpdateSMSRequest struct {
	TwilioEnabled    bool    `json:"twilio_enabled"`
	TwilioAccountSID *string `json:"twilio_account_sid,omitempty"` // empty: none
	TwilioAuthToken  string  `json:"twilio_auth_token,omitempty"`  // write-only
	TwilioFromNumber *string `json:"twilio_from_number,omitempty"` // empty: none
}

// UpdateSMS changes the SMS settings of the server
// @Summary Update SMS settings
// @Description Updates the Twilio settings of the server. A field that is missing keeps its value. An empty account SID or number clears it. The token is write-only, an empty one keeps the saved one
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
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	// Only what the request has: the other fields stay
	patch := map[string]any{"twilio_enabled": req.TwilioEnabled}
	putGiven(patch, map[string]*string{
		"twilio_account_sid": req.TwilioAccountSID, "twilio_from_number": req.TwilioFromNumber,
	})
	// Only overwrite token if provided
	if strings.TrimSpace(req.TwilioAuthToken) != "" {
		patch["twilio_auth_token"] = req.TwilioAuthToken
	}

	// Save to database
	if _, err := h.settingQueries.PatchGlobalSetting(c.Context(), "sms", patch, "sms"); err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to save settings")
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
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	body := strings.TrimSpace(req.Message)
	if body == "" {
		body = "Firmisto test SMS"
	}
	err := sms.Send(c.Context(), strings.TrimSpace(req.ToPhone), body)
	if errors.Is(err, sms.ErrNotConfigured) {
		return webutil.Response(c, fiber.StatusBadRequest, "SMS provider is not configured", nil)
	}
	if err != nil {
		reason := err.Error()
		if refusal, ok := errors.AsType[*sms.Error](err); ok {
			reason = refusal.Answer
		}
		return webutil.Response(c, fiber.StatusBadRequest, "Failed to send test SMS", map[string]any{"error": reason})
	}
	return webutil.Response(c, fiber.StatusOK, "test_sms", map[string]any{"status": "success"})
}
