package server

import (
	"fmt"
	"testing"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

func TestInitNotificationService_SMS(t *testing.T) {
	settings := queries.NewSettingQueries(testutil.NewTestDB(t))

	tests := []struct {
		enabled any
		want    bool
	}{
		{true, true},
		{"true", true},
		{false, false},
		{"false", false},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%T %v", tt.enabled, tt.enabled), func(t *testing.T) {
			err := settings.UpdateGlobalSetting(t.Context(), "sms", map[string]any{
				"twilio_enabled":     tt.enabled,
				"twilio_account_sid": "sid",
				"twilio_auth_token":  "token",
				"twilio_from_number": "+10000000000",
			}, "sms")
			if err != nil {
				t.Fatalf("save settings: %v", err)
			}

			if got := initNotificationService(settings).CanSend(models.NotificationTypeSMS); got != tt.want {
				t.Errorf("CanSend(sms) = %t, want %t", got, tt.want)
			}
		})
	}
}
