package server

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// The command for who has lost the phone and the recovery codes: the password is enough again, the
// sessions end and the user is told.
func TestReset2FA_Command(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	app.enableTwoFactor(t, app.signIn(t, testutil.User1.Email, "user123"))
	mail.Run(t)
	testutil.SetServerEnv(t, app.pool)
	t.Setenv("FIRMISTO_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))

	if err := ResetTwoFactor("nobody@example.com"); err == nil {
		t.Error("reset of an unknown address succeeded")
	}
	if err := ResetTwoFactor(strings.ToUpper(testutil.User1.Email)); err != nil {
		t.Fatalf("reset: %v", err)
	}

	// The environment of the command has another JWT secret, so the old tokens tell nothing here.
	var live int
	if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM session WHERE user_id = $1 AND revoked_at IS NULL`, testutil.User1.ID).Scan(&live); err != nil || live != 0 {
		t.Errorf("%d sessions after the reset (%v), want none", live, err)
	}
	app.assertAlive(t, "sign-in with the password", app.signIn(t, testutil.User1.Email, "user123"))
	if got := mail.One(t, testutil.User1.Email); got.Subject != "The code at sign-in to Firmisto is turned off" {
		t.Errorf("email = %q", got.Subject)
	}
}

// The command for a provider that names people anew: the link goes, the sessions end and the next
// sign-in links the account again.
func TestUnlinkOIDC_Command(t *testing.T) {
	app, idp := oidcApp(t, nil)
	sessionFrom(t, app.oidcSignIn(t, idp, person("s-1", testutil.User1.Email)))
	sessionFrom(t, app.oidcSignIn(t, idp, person("s-2", testutil.User2.Email)))
	testutil.SetServerEnv(t, app.pool)
	t.Setenv("FIRMISTO_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	live := func(userID string) string {
		return app.number(t, `SELECT count(*) FROM session WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	}

	for _, who := range []string{"nobody@example.com", testutil.AdminUser.Email} {
		if _, err := UnlinkOIDC(who); err == nil {
			t.Errorf("unlink of %s succeeded", who)
		}
	}
	users, err := UnlinkOIDC(strings.ToUpper(testutil.User1.Email))
	if err != nil || users != 1 {
		t.Fatalf("unlink: %d, %v", users, err)
	}
	if live(testutil.User1.ID) != "0" || live(testutil.User2.ID) == "0" {
		t.Errorf("sessions: %s of the unlinked, %s of the other", live(testutil.User1.ID), live(testutil.User2.ID))
	}
	if users, err = UnlinkOIDC(AllAccounts); err != nil || users != 1 {
		t.Fatalf("unlink of everybody: %d, %v", users, err)
	}
	if app.number(t, `SELECT count(*) FROM user_identity`) != "0" || live(testutil.User2.ID) != "0" {
		t.Error("a link or a session is left")
	}
	// A new subject with the same address takes the account now.
	sessionFrom(t, app.oidcSignIn(t, idp, person("s-new", testutil.User1.Email)))
}
