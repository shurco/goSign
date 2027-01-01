package server

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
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
	t.Setenv("GOSIGN_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))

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
	if got := mail.One(t, testutil.User1.Email); got.Subject != "The code at sign-in to goSign is turned off" {
		t.Errorf("email = %q", got.Subject)
	}
}
