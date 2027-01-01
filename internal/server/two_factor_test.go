package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/shurco/gosign/internal/testutil"
)

func totpCode(t *testing.T, secret string) string {
	t.Helper()

	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("generate code: %v", err)
	}
	return code
}

// The server keeps the secret until the first right code, and never takes one from the client.
func TestTwoFactor_SecretStaysOnServer(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")
	const own = "JBSWY3DPEHPK3PXP" // a secret the client has chosen
	verify := func(body string) answer {
		return app.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/verify", body)
	}
	withOwnSecret := fmt.Sprintf(`{"code":%q,"secret":%q}`, totpCode(t, own), own)

	assertAnswer(t, "verify without a setup", verify(withOwnSecret), http.StatusBadRequest, "validation_failed")
	app.assert(t, s.auth(), http.MethodPost, "/v1/auth/2fa/enable", `{}`, http.StatusBadRequest, "validation_failed")
	app.assert(t, s.auth(), http.MethodPost, "/v1/auth/2fa/enable", `{"password":"wrong"}`, http.StatusBadRequest, "current_password_invalid")
	assertAnswer(t, "verify after a refused setup", verify(withOwnSecret), http.StatusBadRequest, "validation_failed")

	secret := app.setUpTwoFactor(t, s)
	assertAnswer(t, "code of another secret", verify(withOwnSecret), http.StatusBadRequest, "invalid_2fa_code")
	app.assertAlive(t, "sign-in before the first right code", app.signIn(t, testutil.User1.Email, "user123"))

	assertAnswer(t, "right code", verify(fmt.Sprintf(`{"code":%q}`, totpCode(t, secret))), http.StatusOK, "")
}

// setUpTwoFactor asks for a secret and returns it, without the first code.
func (a accessApp) setUpTwoFactor(t *testing.T, s session) string {
	t.Helper()

	got := a.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/enable", `{"password":"user123"}`)
	var setup struct {
		Secret string `json:"secret"`
		QRCode string `json:"qr_code"`
	}
	if err := json.Unmarshal(got.Data, &setup); err != nil || setup.Secret == "" || !strings.HasPrefix(setup.QRCode, "data:image/png;base64,") {
		t.Fatalf("enable: %d %s", got.status, got.body)
	}
	return setup.Secret
}

// Turning it on or off ends the other sessions, and the one of the caller goes on.
func TestTwoFactor_EndsOtherSessions(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	first, other := app.signIn(t, testutil.User1.Email, "user123"), app.signIn(t, testutil.User1.Email, "user123")
	secret := app.setUpTwoFactor(t, first)

	app.assert(t, first.auth(), http.MethodPost, "/v1/auth/2fa/verify", fmt.Sprintf(`{"code":%q}`, totpCode(t, secret)), http.StatusOK, "")
	app.assertEnded(t, "other session after enabling", other)
	app.assertAlive(t, "the session that has enabled it", first)

	// The password alone must not replace the secret: turning it off needs a code too.
	app.assert(t, first.auth(), http.MethodPost, "/v1/auth/2fa/enable", `{"password":"user123"}`, http.StatusBadRequest, "validation_failed")

	if got := app.trySignIn(t, testutil.User1.Email, "user123", ""); got.status != http.StatusOK || !strings.Contains(got.body, `"requires_2fa":true`) {
		t.Errorf("sign-in without a code: %d %s, want a request for it", got.status, got.body)
	}
	assertAnswer(t, "sign-in with a wrong code", app.trySignIn(t, testutil.User1.Email, "user123", "abcdef"), http.StatusBadRequest, "invalid_2fa_code")
	other = sessionFrom(t, app.trySignIn(t, testutil.User1.Email, "user123", totpCode(t, secret)))

	disable := func(password, code string) answer {
		return app.send(t, first.auth(), http.MethodPost, "/v1/auth/2fa/disable", fmt.Sprintf(`{"password":%q,"code":%q}`, password, code))
	}
	assertAnswer(t, "disable with a wrong password", disable("wrong", totpCode(t, secret)), http.StatusBadRequest, "current_password_invalid")
	assertAnswer(t, "disable with a wrong code", disable("user123", "abcdef"), http.StatusBadRequest, "invalid_2fa_code")
	assertAnswer(t, "disable", disable("user123", totpCode(t, secret)), http.StatusOK, "")
	app.assertEnded(t, "other session after disabling", other)
	app.assertAlive(t, "the session that has disabled it", first)
	app.assertAlive(t, "sign-in without a code", app.signIn(t, testutil.User1.Email, "user123"))
}
