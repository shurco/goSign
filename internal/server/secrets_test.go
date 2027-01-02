package server

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

// databaseDump is every row of the tables that hold secrets and tokens, as a backup has them.
func databaseDump(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()

	var dump strings.Builder
	for _, table := range []string{"setting", "webhook", `"user"`, "password_reset_token", "email_verification_token"} {
		var rows string
		if err := pool.QueryRow(t.Context(), `SELECT COALESCE(string_agg(r::text, E'\n'), '') FROM `+table+` r`).Scan(&rows); err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
		dump.WriteString(rows)
	}
	return dump.String()
}

func TestSecrets_EncryptedAtRest(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for _, r := range []settingsRequest{
		{http.MethodPut, "/v1/server/settings/email", `{"smtp_host":"mail.example","smtp_user":"u","smtp_pass":"hidden-smtp","from_email":"sign@example.com"}`},
		{http.MethodPut, "/v1/server/settings/sms", `{"twilio_auth_token":"hidden-sms"}`},
		{http.MethodPut, "/v1/server/settings/storage", `{"provider":"s3","secret_access_key":"hidden-storage"}`},
		{http.MethodPut, "/v1/server/settings/geolocation", `{"maxmind_license_key":"hidden-4242"}`},
	} {
		app.assert(t, admin, r.method, r.path, r.body, http.StatusOK, "")
	}
	hook := "/v1/settings/webhooks/" + app.newWebhook(t, admin) // its secret is "hidden"
	app.assert(t, admin, http.MethodPut, hook, `{"url":"https://a.example","events":["*"],"secret":"hidden-webhook"}`, http.StatusOK, "")
	session := app.signIn(t, testutil.User1.Email, "user123")
	otpSecret := app.setUpTwoFactor(t, session)
	app.assert(t, session.auth(), http.MethodPost, "/v1/auth/2fa/enable", fmt.Sprintf(`{"password":"user123","code":%q}`, totpCode(t, otpSecret)), http.StatusOK, "")

	dump := databaseDump(t, app.pool)
	if !strings.Contains(dump, "mail.example") || strings.Contains(dump, "hidden") || strings.Contains(dump, otpSecret) {
		t.Error("the database has a secret as plain text")
	}

	// The settings work with the values that were entered.
	if ready, err := mail.Ready(t.Context()); !ready {
		t.Errorf("the server cannot send email after the settings are saved: %v", err)
	}
	settings := app.send(t, admin, http.MethodGet, "/v1/server/settings", "")
	for _, flag := range []string{"smtp_pass_set", "twilio_auth_token_set", "secret_access_key_set", "maxmind_license_key_set"} {
		if !strings.Contains(settings.body, `"`+flag+`":true`) {
			t.Errorf("settings: %s, want %s", settings.body, flag)
		}
	}
	for _, part := range []string{"enc:v1:", "masked", "4242"} { // the end of the license key
		if strings.Contains(settings.body, part) {
			t.Errorf("settings: %s, want no part of a secret", settings.body)
		}
	}
}

// Old plain text: email is not configured, and the administrator sees that the password is missing.
func TestSecrets_PlaintextPasswordIsNotConfigured(t *testing.T) {
	app := newAccessApp(t)
	app.exec(t, `UPDATE setting SET value = value || '{"smtp_user":"u","smtp_pass":"old-plain-text"}' WHERE key = 'smtp'`)

	if ready, _ := mail.Ready(t.Context()); ready {
		t.Error("email is configured with a password that is not encrypted")
	}
	got := app.send(t, as(t, testutil.AdminUser, ""), http.MethodGet, "/v1/server/settings", "")
	if got.status != http.StatusOK || !strings.Contains(got.body, `"smtp_pass_set":false`) || strings.Contains(got.body, "old-plain-text") {
		t.Errorf("settings: %d %s, want them with smtp_pass_set false", got.status, got.body)
	}
}

// A 2FA secret that cannot be read never lets a code of the app in. The user gets in again with a
// recovery code or with the help of the operator, and can still reset the password meanwhile.
func TestTwoFactor_UnreadableSecret(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	const plain = "JBSWY3DPEHPK3PXP"
	enable := func(s session) session {
		t.Helper()
		app.enableTwoFactor(t, s)
		return s
	}
	damage := func() {
		t.Helper()
		app.exec(t, `UPDATE "user" SET otp_secret = $2 WHERE id = $1`, testutil.User1.ID, plain)
	}
	assertRefused := func(step string, got answer) {
		t.Helper()
		assertAnswer(t, step, got, http.StatusInternalServerError, "internal")
		if strings.Contains(got.body, plain) || strings.Contains(got.body, "token") {
			t.Errorf("%s: %s, want neither the secret nor a session", step, got.body)
		}
	}

	s := enable(app.signIn(t, testutil.User1.Email, "user123"))
	damage()
	assertRefused("sign-in", app.answerChallenge(t, app.challenge(t), totpCode(t, plain)))
	assertRefused("turning off", app.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/disable", fmt.Sprintf(`{"password":"user123","code":%q}`, totpCode(t, plain))))

	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	if !strings.Contains(string(readme), "firmisto reset-2fa ") || !strings.Contains(string(readme), "\n### Secrets that cannot be read\n") {
		t.Error("README has no section with the command for the operator")
	}
	if err := queries.NewUserQueries(app.pool).ResetTwoFactor(t.Context(), testutil.User1.Email, func(queries.Querier, string) error { return nil }); err != nil {
		t.Fatalf("reset: %v", err)
	}
	enable(app.signIn(t, testutil.User1.Email, "user123"))

	damage()
	assertAnswer(t, "password reset", app.resetPassword(t, resetLink(t, testutil.User1.ID), newPassword), http.StatusOK, "")
	got := app.trySignIn(t, testutil.User1.Email, newPassword)
	if got.status != http.StatusOK || !strings.Contains(got.body, `"two_factor":true`) || refreshCookie(got.header) != nil {
		t.Errorf("sign-in with the new password: %d %s, want the request for a code", got.status, got.body)
	}
}

// The server stops before it can write anything with the wrong key.
func TestSecrets_WrongKeyAtStart(t *testing.T) {
	testutil.NewTestRedis(t)
	useDataDir(t)
	pool := testutil.NewTestDB(t)
	t.Cleanup(func() { testutil.UseSecretKey(t) }) // Run sets the key of the environment
	if err := queries.CheckSecretKey(t.Context(), pool); err != nil {
		t.Fatalf("first start: %v", err)
	}
	testutil.SetServerEnv(t, pool)
	t.Setenv("FIRMISTO_HTTP_ADDR", "no address") // a server that takes the wrong key stops here
	t.Setenv("FIRMISTO_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("w", 32))))

	before := databaseDump(t, pool)
	if err := Run(); err == nil || !strings.Contains(err.Error(), "FIRMISTO_SECRET_KEY") {
		t.Errorf("Run() = %v, want an error that names FIRMISTO_SECRET_KEY", err)
	}
	if databaseDump(t, pool) != before {
		t.Error("the server changed the database")
	}
}
