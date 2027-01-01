package server

import (
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

// A challenge that waits for its code ends when 2FA is turned off or reset.
func TestChallenge_TwoFactorGone(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")

	_, codes := app.enableTwoFactor(t, s)
	pending := app.challenge(t)
	app.assert(t, s.auth(), http.MethodPost, "/v1/auth/2fa/disable", `{"password":"user123","code":"`+codes[0]+`"}`, http.StatusOK, "")
	assertAnswer(t, "turned off meanwhile", app.answerChallenge(t, pending, codes[1]), http.StatusBadRequest, "sign_in_expired")

	_, codes = app.enableTwoFactor(t, s)
	pending = app.challenge(t)
	nothing := func(queries.Querier, string) error { return nil }
	if err := queries.NewUserQueries(app.pool).ResetTwoFactor(t.Context(), testutil.User1.Email, nothing); err != nil {
		t.Fatalf("reset: %v", err)
	}
	assertAnswer(t, "reset meanwhile", app.answerChallenge(t, pending, codes[0]), http.StatusBadRequest, "sign_in_expired")
}

// Of right codes at once for one challenge only one opens a session.
func TestChallenge_OneSessionConcurrent(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	_, codes := app.enableTwoFactor(t, app.signIn(t, testutil.User1.Email, "user123"))
	pending := app.challenge(t)

	won := atOnce(6, func(i int) int { return app.answerChallenge(t, pending, codes[i]).status })
	if won != 1 {
		t.Errorf("%d sessions from one challenge, want 1", won)
	}
}

// Five wrong codes send one email a day, also when no challenge was taken to its end.
func TestChallenge_WrongCodesMail(t *testing.T) {
	app := limitApp(t) // the codes are counted in Redis
	mail := app.useMail(t)
	app.enableTwoFactor(t, app.signIn(t, testutil.User1.Email, "user123"))
	mail.Run(t) // the email about turning on
	wrong := func(challenge string, times int) {
		t.Helper()
		for range times {
			app.answerChallenge(t, challenge, "abcdefghij")
		}
	}

	wrong(app.challenge(t), 4)
	if sent := mail.Run(t); len(sent) != 0 {
		t.Errorf("emails = %+v, want none after four wrong codes", sent)
	}
	second := app.challenge(t)
	wrong(second, 1)
	if got := mail.One(t, testutil.User1.Email); got.Subject != "Wrong codes at sign-in to your Firmisto account" {
		t.Errorf("email = %q", got.Subject)
	}
	wrong(second, 4) // ends the second challenge
	if sent := mail.Run(t); len(sent) != 0 {
		t.Errorf("emails = %+v, want one a day", sent)
	}
}
