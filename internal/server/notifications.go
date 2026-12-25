package server

import (
	"context"

	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/notification"
	"github.com/shurco/gosign/pkg/utils"
)

// initNotificationService registers email (SMTP) and SMS (Twilio) providers
// based on global settings stored in the database.
func initNotificationService(settingQueries *queries.SettingQueries) *notification.Service {
	svc := notification.NewService()
	ctx := context.Background()

	// A password that cannot be read is empty here, and a server without a sign-in needs none.
	settings, err := settingQueries.GetAllGlobalSettings(ctx)
	if err != nil {
		logging.Log.Warn().Err(err).Msg("Email is not configured")
	} else if smtp := settings["smtp"]; utils.GetStringFromMap(smtp, "provider", "smtp") == "smtp" {
		svc.RegisterProvider(notification.NewEmailProvider(mail.SMTPFromSettings(smtp)))
	}

	smsMap, err := settingQueries.GetGlobalSetting(ctx, "sms")
	if err != nil {
		logging.Log.Warn().Err(err).Msg("SMS is not configured")
	} else if utils.GetBoolFromMap(smsMap, "twilio_enabled", false) {
		svc.RegisterProvider(notification.NewSMSProvider(notification.TwilioConfig{
			AccountSID: utils.GetStringFromMap(smsMap, "twilio_account_sid", ""),
			AuthToken:  utils.GetStringFromMap(smsMap, "twilio_auth_token", ""),
			FromNumber: utils.GetStringFromMap(smsMap, "twilio_from_number", ""),
			Enabled:    true,
		}))
	}

	return svc
}
