package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	public "github.com/shurco/gosign/internal/handlers/public"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/testutil"
)

func TestInitNotificationService_Email(t *testing.T) {
	pool := testutil.NewTestDB(t)
	settings := queries.NewSettingQueries(pool)
	assertCanSend := func(step string, want bool) {
		t.Helper()
		if got := initNotificationService(settings).CanSend(models.NotificationTypeEmail); got != want {
			t.Errorf("%s: CanSend(email) = %t, want %t", step, got, want)
		}
	}

	// The migrations seed a host and a from address, but no user and password.
	assertCanSend("seeded settings", false)

	for _, missing := range []string{"", "smtp_host", "from_email", "smtp_user", "smtp_pass"} {
		smtp := map[string]any{
			"provider":   "smtp",
			"smtp_host":  "smtp.example.com",
			"smtp_port":  "587",
			"smtp_user":  "user",
			"smtp_pass":  "pass",
			"from_email": "noreply@example.com",
		}
		if missing != "" {
			smtp[missing] = ""
		}
		if _, err := settings.PatchGlobalSetting(t.Context(), "smtp", smtp, "email"); err != nil {
			t.Fatalf("save settings: %v", err)
		}
		assertCanSend(fmt.Sprintf("missing %q", missing), missing == "")
	}

	// Settings saved without a provider work after a restart as they did when they were saved.
	if _, err := settings.PatchGlobalSetting(t.Context(), "smtp", map[string]any{"smtp_pass": "pass"}, "email"); err != nil {
		t.Fatalf("save password: %v", err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE setting SET value = value - 'provider' WHERE key = 'smtp'`); err != nil {
		t.Fatalf("remove provider: %v", err)
	}
	assertCanSend("no provider", true)
}

// A new installation has only the seeded settings: sign-up must refuse, not leave an unverified account.
func TestSignUp_SeededEmailSettings(t *testing.T) {
	pool := testutil.NewTestDB(t)
	prev := queries.DB
	queries.New(pool)
	service := initNotificationService(queries.NewSettingQueries(pool))
	public.SetAuthMailer(services.NewAuthMailer(service, "https://app.example.com"))
	t.Cleanup(func() {
		queries.DB = prev
		public.SetAuthMailer(&services.AuthMailer{})
	})

	app := fiber.New()
	app.Post("/", public.SignUp)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(
		`{"email":"new@example.com","password":"SecureP@ss1","first_name":"New","last_name":"User"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), "Email is not configured. Contact the administrator.") {
		t.Errorf("got %d %s, want 503 Email is not configured", resp.StatusCode, body)
	}
	if _, err := queries.DB.GetUserByEmail(t.Context(), "new@example.com"); err == nil {
		t.Error("user was created")
	}
}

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
			_, err := settings.PatchGlobalSetting(t.Context(), "sms", map[string]any{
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
