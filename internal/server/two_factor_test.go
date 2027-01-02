package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

func totpCode(t *testing.T, secret string) string {
	t.Helper()
	return totpCodeAt(t, secret, 0)
}

// totpCodeAt is the code of the step that is so many steps from now. The server takes the neighbours
// of the step of now, and every code once: a test that needs a second code takes the next one.
func totpCodeAt(t *testing.T, secret string, steps int) string {
	t.Helper()

	code, err := totp.GenerateCode(secret, time.Now().Add(time.Duration(steps)*30*time.Second))
	if err != nil {
		t.Fatalf("generate code: %v", err)
	}
	return code
}

// The server makes and keeps the secret until the first right code, and never takes one from the client.
func TestTwoFactor_SecretStaysOnServer(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")
	const own = "JBSWY3DPEHPK3PXP" // a secret the client has chosen
	enable := func(body string) answer {
		return app.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/enable", body)
	}
	withOwnSecret := fmt.Sprintf(`{"password":"user123","code":%q,"secret":%q}`, totpCode(t, own), own)

	assertAnswer(t, "enable without a setup", enable(withOwnSecret), http.StatusBadRequest, "validation_failed")
	app.assert(t, s.auth(), http.MethodPost, "/v1/auth/2fa/setup", `{}`, http.StatusBadRequest, "validation_failed")
	app.assert(t, s.auth(), http.MethodPost, "/v1/auth/2fa/setup", `{"password":"wrong"}`, http.StatusBadRequest, "current_password_invalid")
	assertAnswer(t, "enable after a refused setup", enable(withOwnSecret), http.StatusBadRequest, "validation_failed")

	secret := app.setUpTwoFactor(t, s)
	assertAnswer(t, "code of another secret", enable(withOwnSecret), http.StatusBadRequest, "invalid_2fa_code")
	assertAnswer(t, "wrong password", enable(fmt.Sprintf(`{"password":"wrong","code":%q}`, totpCode(t, secret))), http.StatusBadRequest, "current_password_invalid")
	app.assertAlive(t, "sign-in before the first right code", app.signIn(t, testutil.User1.Email, "user123"))
}

// Turning 2FA on gives ten recovery codes once; the app code and a recovery code finish a sign-in.
func TestTwoFactor_EnableRoundTrip(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	s := app.signIn(t, testutil.User1.Email, "user123")
	secret, codes := app.enableTwoFactor(t, s)

	if len(codes) != 10 {
		t.Fatalf("%d recovery codes, want 10", len(codes))
	}
	if got := mail.One(t, testutil.User1.Email); got.Subject != "A code from an app is now asked at sign-in to Firmisto" {
		t.Errorf("email = %q", got.Subject)
	}
	if got := app.send(t, s.auth(), http.MethodGet, "/v1/users/me", ""); !strings.Contains(got.body, `"two_factor":true`) {
		t.Errorf("profile: %s, want two_factor", got.body)
	}

	// The password alone must not replace the secret: turning it off needs a code too.
	app.assert(t, s.auth(), http.MethodPost, "/v1/auth/2fa/setup", `{"password":"user123"}`, http.StatusBadRequest, "validation_failed")

	app.assertAlive(t, "code of the app", sessionFrom(t, app.answerChallenge(t, app.challenge(t), totpCodeAt(t, secret, 1))))
	app.assertAlive(t, "recovery code", sessionFrom(t, app.answerChallenge(t, app.challenge(t), strings.ToUpper(codes[0]))))
	if got := mail.One(t, testutil.User1.Email); got.Subject != "A recovery code of your Firmisto account was used" {
		t.Errorf("email = %q", got.Subject)
	}
	assertAnswer(t, "used recovery code", app.answerChallenge(t, app.challenge(t), codes[0]), http.StatusBadRequest, "invalid_2fa_code")
}

// The profile counts the recovery codes that still work.
func TestTwoFactor_RecoveryCodesLeft(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")
	left := func(when string, want int) {
		t.Helper()
		got := app.send(t, s.auth(), http.MethodGet, "/v1/users/me", "")
		var profile models.Profile
		if err := json.Unmarshal(got.Data, &profile); err != nil || profile.User.RecoveryCodesLeft != want {
			t.Errorf("%s: recovery_codes_left = %d (%v), want %d", when, profile.User.RecoveryCodesLeft, err, want)
		}
	}

	left("2FA off", 0)
	_, codes := app.enableTwoFactor(t, s)
	left("2FA just turned on", 10)
	sessionFrom(t, app.answerChallenge(t, app.challenge(t), codes[0]))
	left("one code used", 9)
}

// A code of the app that was taken does not work again.
func TestTOTP_ReplayRejected(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	secret, _ := app.enableTwoFactor(t, app.signIn(t, testutil.User1.Email, "user123"))
	code := totpCodeAt(t, secret, 1)

	sessionFrom(t, app.answerChallenge(t, app.challenge(t), code))
	assertAnswer(t, "the same code", app.answerChallenge(t, app.challenge(t), code), http.StatusBadRequest, "invalid_2fa_code")
	assertAnswer(t, "an earlier code", app.answerChallenge(t, app.challenge(t), totpCode(t, secret)), http.StatusBadRequest, "invalid_2fa_code")
}

// A challenge works once and ends with a change of the password.
func TestChallenge_Ends(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")
	_, codes := app.enableTwoFactor(t, s)

	challenge := app.challenge(t)
	sessionFrom(t, app.answerChallenge(t, challenge, codes[0]))
	assertAnswer(t, "used challenge", app.answerChallenge(t, challenge, codes[1]), http.StatusBadRequest, "sign_in_expired")
	assertAnswer(t, "unknown challenge", app.answerChallenge(t, "nothing", codes[1]), http.StatusBadRequest, "sign_in_expired")

	challenge = app.challenge(t)
	app.assert(t, s.auth(), http.MethodPost, "/v1/users/me/password", `{"current_password":"user123","new_password":"`+newPassword+`"}`, http.StatusOK, "")
	assertAnswer(t, "password changed meanwhile", app.answerChallenge(t, challenge, codes[1]), http.StatusBadRequest, "sign_in_expired")
}

func TestChallenge_FiveFailures(t *testing.T) {
	app := limitApp(t) // the tries are counted in Redis
	_, codes := app.enableTwoFactor(t, app.signIn(t, testutil.User1.Email, "user123"))
	challenge := app.challenge(t)

	for range 4 {
		assertAnswer(t, "wrong code", app.answerChallenge(t, challenge, "abcdefghij"), http.StatusBadRequest, "invalid_2fa_code")
	}
	assertAnswer(t, "fifth wrong code", app.answerChallenge(t, challenge, "abcdefghij"), http.StatusBadRequest, "sign_in_expired")
	assertAnswer(t, "right code afterwards", app.answerChallenge(t, challenge, codes[0]), http.StatusBadRequest, "sign_in_expired")
}

// Turning it on or off ends the other sessions, and the one of the caller goes on. Off needs the
// password and a code, which may be a recovery code: the phone may be lost.
func TestTwoFactor_EndsOtherSessions(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	first, other := app.signIn(t, testutil.User1.Email, "user123"), app.signIn(t, testutil.User1.Email, "user123")
	secret, codes := app.enableTwoFactor(t, first)
	app.assertEnded(t, "other session after enabling", other)
	app.assertAlive(t, "the session that has enabled it", first)

	other = sessionFrom(t, app.answerChallenge(t, app.challenge(t), totpCodeAt(t, secret, 1)))

	disable := func(password, code string) answer {
		return app.send(t, first.auth(), http.MethodPost, "/v1/auth/2fa/disable", fmt.Sprintf(`{"password":%q,"code":%q}`, password, code))
	}
	assertAnswer(t, "disable with a wrong password", disable("wrong", codes[0]), http.StatusBadRequest, "current_password_invalid")
	assertAnswer(t, "disable with a wrong code", disable("user123", "abcdefghij"), http.StatusBadRequest, "invalid_2fa_code")
	assertAnswer(t, "disable", disable("user123", codes[0]), http.StatusOK, "")
	app.assertEnded(t, "other session after disabling", other)
	app.assertAlive(t, "the session that has disabled it", first)
	app.assertAlive(t, "sign-in without a code", app.signIn(t, testutil.User1.Email, "user123"))
}

// New recovery codes take the place of the old ones, and the user is told.
func TestRecovery_Replaced(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	s := app.signIn(t, testutil.User1.Email, "user123")
	_, codes := app.enableTwoFactor(t, s)
	mail.Run(t) // the email about turning on

	got := app.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/recovery-codes", fmt.Sprintf(`{"password":"user123","code":%q}`, codes[0]))
	fresh := recoveryCodes(t, got)
	// The old code that has made the new ones was used too.
	subjects := map[string]bool{}
	for _, sent := range mail.Run(t) {
		subjects[sent.Subject] = true
	}
	if !subjects["Your Firmisto account has new recovery codes"] {
		t.Errorf("emails = %v, want the one about new codes", subjects)
	}
	assertAnswer(t, "old code", app.answerChallenge(t, app.challenge(t), codes[1]), http.StatusBadRequest, "invalid_2fa_code")
	sessionFrom(t, app.answerChallenge(t, app.challenge(t), fresh[0]))
}

func TestSecret_EncryptedAtRest(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	secret, codes := app.enableTwoFactor(t, app.signIn(t, testutil.User1.Email, "user123"))

	var stored, hashes string
	if err := app.pool.QueryRow(t.Context(), `
		SELECT otp_secret, (SELECT string_agg(code_hash, ' ') FROM recovery_code WHERE user_id = u.id)
		FROM "user" u WHERE id = $1`, testutil.User1.ID).Scan(&stored, &hashes); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "enc:v1:") || strings.Contains(stored, secret) {
		t.Errorf("the secret is stored as %q", stored)
	}
	for _, code := range codes {
		if strings.Contains(hashes, strings.ReplaceAll(code, "-", "")) {
			t.Error("a recovery code is stored as it is")
		}
	}
}

// setUpTwoFactor asks for a secret and returns it, without the first code.
func (a accessApp) setUpTwoFactor(t *testing.T, s session) string {
	t.Helper()

	return setupSecret(t, a.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/setup", `{"password":"user123"}`))
}

// setupSecret reads the answer of a setup.
func setupSecret(t *testing.T, got answer) string {
	t.Helper()

	var setup struct {
		Secret string `json:"secret"`
		QRCode string `json:"qr_code"`
	}
	if err := json.Unmarshal(got.Data, &setup); err != nil || setup.Secret == "" || !strings.HasPrefix(setup.QRCode, "data:image/png;base64,") {
		t.Fatalf("setup: %d %s", got.status, got.body)
	}
	return setup.Secret
}

// enableTwoFactor turns 2FA on for User1 with the code of now and returns the secret and the recovery codes.
func (a accessApp) enableTwoFactor(t *testing.T, s session) (secret string, codes []string) {
	t.Helper()

	secret = a.setUpTwoFactor(t, s)
	got := a.send(t, s.auth(), http.MethodPost, "/v1/auth/2fa/enable", fmt.Sprintf(`{"password":"user123","code":%q}`, totpCode(t, secret)))
	return secret, recoveryCodes(t, got)
}

func recoveryCodes(t *testing.T, got answer) []string {
	t.Helper()

	var data struct {
		Codes []string `json:"recovery_codes"`
	}
	if err := json.Unmarshal(got.Data, &data); got.status != http.StatusOK || err != nil || len(data.Codes) == 0 {
		t.Fatalf("recovery codes: %d %s", got.status, got.body)
	}
	return data.Codes
}

// challenge passes the password of User1, whose 2FA is on.
func (a accessApp) challenge(t *testing.T) string {
	t.Helper()

	got := a.trySignIn(t, testutil.User1.Email, "user123")
	var data struct {
		TwoFactor bool   `json:"two_factor"`
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(got.Data, &data); got.status != http.StatusOK || err != nil || !data.TwoFactor || data.Challenge == "" || refreshCookie(got.header) != nil {
		t.Fatalf("sign-in with 2FA: %d %s, want a challenge and no session", got.status, got.body)
	}
	return data.Challenge
}

func (a accessApp) answerChallenge(t *testing.T, challenge, code string) answer {
	t.Helper()
	return a.send(t, auth{}, http.MethodPost, "/v1/auth/2fa/challenge", fmt.Sprintf(`{"challenge":%q,"code":%q}`, challenge, code))
}
