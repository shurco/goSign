package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/config"
	public "github.com/shurco/firmisto/internal/handlers/public"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

const (
	setupPath        = "/v1/auth/setup"
	registrationPath = "/v1/server/settings/registration"
)

func setupBody(token, email string) string {
	return fmt.Sprintf(`{"token":%q,"email":%q,"password":"SecureP@ss1","first_name":"Ada","last_name":"Admin"}`, token, email)
}

// newEmptyApp is the app of a server that has just been installed.
func newEmptyApp(t *testing.T) accessApp {
	t.Helper()

	testutil.UseRedis(t)
	app := newAccessApp(t)
	app.exec(t, `TRUNCATE "user" CASCADE`)
	// As a start does: the setup link is bound to what it writes.
	if err := queries.CheckSecretKey(t.Context(), app.pool); err != nil {
		t.Fatalf("CheckSecretKey: %v", err)
	}
	return app
}

// setupToken is the token of the link of a server that has started: the start writes what it is bound to.
func (a accessApp) setupToken(t *testing.T) string {
	t.Helper()

	if err := queries.CheckSecretKey(t.Context(), a.pool); err != nil {
		t.Fatalf("CheckSecretKey: %v", err)
	}
	token, err := public.SetupToken(t.Context())
	if err != nil {
		t.Fatalf("SetupToken: %v", err)
	}
	return token
}

func (a accessApp) countUsers(t *testing.T, where string, args ...any) (users int) {
	t.Helper()

	if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM "user" WHERE `+where, args...).Scan(&users); err != nil {
		t.Fatalf("count users: %v", err)
	}
	return users
}

func (a accessApp) assertNoUser(t *testing.T, email string) {
	t.Helper()

	if n := a.countUsers(t, `email = $1`, email); n != 0 {
		t.Errorf("%s has an account", email)
	}
}

// Whoever finds a new server first must not own it.
func TestSetup_TokenRequired(t *testing.T) {
	app := newEmptyApp(t)
	signUp := `{"email":"stranger@example.com","password":"SecureP@ss1","first_name":"A","last_name":"B"}`

	app.assert(t, auth{}, http.MethodPost, "/v1/auth/signup", signUp, http.StatusForbidden, "setup_required")
	app.assert(t, auth{}, http.MethodPost, setupPath, setupBody("", "stranger@example.com"), http.StatusBadRequest, "validation_failed")
	app.assert(t, auth{}, http.MethodPost, setupPath, setupBody(strings.Repeat("0", 64), "stranger@example.com"), http.StatusBadRequest, "token_invalid")
	if n := app.countUsers(t, `true`); n != 0 {
		t.Fatalf("%d users without the token", n)
	}

	app.assert(t, auth{}, http.MethodPost, setupPath, setupBody(app.setupToken(t), "Ada@Example.com"), http.StatusOK, "")
	if n := app.countUsers(t, `email = 'ada@example.com' AND role = 3 AND email_verified`); n != 1 {
		t.Error("the first user is not a verified administrator of the server")
	}
	app.signIn(t, "ada@example.com", "SecureP@ss1")
}

func TestSetup_ConcurrentFirst(t *testing.T) {
	app := newEmptyApp(t)
	token := app.setupToken(t)

	won := atOnce(6, func(i int) int {
		return app.send(t, auth{}, http.MethodPost, setupPath, setupBody(token, fmt.Sprintf("admin%d@example.com", i))).status
	})

	if users := app.countUsers(t, `true`); won != 1 || users != 1 {
		t.Errorf("%d requests have won and there are %d users, want 1 and 1", won, users)
	}
}

// The link stays in the log, so it must be worth nothing after the first user.
func TestSetup_ClosedAfterFirst(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t) // has the users of the fixtures

	app.assert(t, auth{}, http.MethodPost, setupPath, setupBody(app.setupToken(t), "late@example.com"), http.StatusBadRequest, "token_invalid")
	app.assertNoUser(t, "late@example.com")
}

func TestSetup_LinkInLog(t *testing.T) {
	log := testutil.CaptureLog(t)
	app := newEmptyApp(t)
	cfg := config.Default()
	cfg.AppURL = testAppURL
	token := app.setupToken(t)

	if err := logSetupLink(t.Context(), cfg); err != nil {
		t.Fatalf("logSetupLink: %v", err)
	}
	if link := testAppURL + "/setup#token=" + token; !strings.Contains(log.String(), link) {
		t.Errorf("log = %s, want the link %s", log, link)
	}

	app.assert(t, auth{}, http.MethodPost, setupPath, setupBody(token, "ada@example.com"), http.StatusOK, "")
	log.Reset()
	if err := logSetupLink(t.Context(), cfg); err != nil {
		t.Fatalf("logSetupLink: %v", err)
	}
	if strings.Contains(log.String(), "token=") {
		t.Errorf("log = %s, want no link on a server with users", log)
	}
}

// A wiped database, or another one with the same secret key, must not take a token from an old log.
func TestSetup_TokenDiesWithDatabase(t *testing.T) {
	app := newEmptyApp(t)
	old := app.setupToken(t)
	app.exec(t, `DELETE FROM setting WHERE key = 'secret_key_check'`) // as in a new database

	token := app.setupToken(t)

	if token == old {
		t.Fatal("two databases have the same token")
	}
	app.assert(t, auth{}, http.MethodPost, setupPath, setupBody(old, "old@example.com"), http.StatusBadRequest, "token_invalid")
	app.assert(t, auth{}, http.MethodPost, setupPath, setupBody(token, "ada@example.com"), http.StatusOK, "")
}

// The sign-in page offers a new account only if anybody can make one.
func TestAuthMethods_Registration(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	methods := func() string { return string(app.send(t, auth{}, http.MethodGet, "/v1/auth/methods", "").Data) }

	if got := methods(); got != `{"password":true}` {
		t.Errorf("closed server: %s", got)
	}
	testutil.OpenRegistration(t, app.pool)
	if got := methods(); got != `{"password":true,"registration":true}` {
		t.Errorf("open server: %s", got)
	}
}

func TestSignup_InviteOnlyDefault(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	admin := as(t, testutil.AdminUser, "")

	// The answer is the same for an address that has an account: nobody learns who has one.
	for _, email := range []string{"new@example.com", testutil.User1.Email} {
		assertAnswer(t, email, app.signUp(t, email, ""), http.StatusForbidden, "registration_closed")
	}
	app.assertNoUser(t, "new@example.com")

	app.assert(t, admin, http.MethodPut, registrationPath, `{"mode":"open"}`, http.StatusOK, "")
	assertData(t, "the setting", app.send(t, admin, http.MethodGet, registrationPath, ""), "mode", "open")
	if got := app.signUp(t, "new@example.com", ""); got.status != http.StatusOK {
		t.Fatalf("sign-up on an open server: %d %s", got.status, got.body)
	}
	mail.One(t, "new@example.com")

	app.assert(t, admin, http.MethodPut, registrationPath, `{"mode":"invite"}`, http.StatusOK, "")
	assertAnswer(t, "closed again", app.signUp(t, "later@example.com", ""), http.StatusForbidden, "registration_closed")
}

func TestSignup_InvitationWhileClosed(t *testing.T) {
	app, mail, _, owner := inviteStand(t)
	token := app.invite(t, mail, owner, "new@example.com", "member")

	assertAnswer(t, "another address", app.signUp(t, "other@example.com", token), http.StatusForbidden, "invitation_email_mismatch")
	assertAnswer(t, "unknown token", app.signUp(t, "other@example.com", strings.Repeat("a", 64)), http.StatusForbidden, "invitation_invalid")
	app.assertNoUser(t, "other@example.com")
	assertData(t, "the invited one", app.signUp(t, "new@example.com", token), "invitation", "accepted")
}

func TestRegistration_Setting(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	assertData(t, "a new server", app.send(t, admin, http.MethodGet, registrationPath, ""), "mode", "invite")
	for _, bad := range []string{`{}`, `{"mode":""}`, `{"mode":"closed"}`} {
		app.assert(t, admin, http.MethodPut, registrationPath, bad, http.StatusBadRequest, "validation_failed")
	}
	app.assert(t, as(t, testutil.User1, ""), http.MethodPut, registrationPath, `{"mode":"open"}`, http.StatusForbidden, "forbidden")
	assertData(t, "after refused changes", app.send(t, admin, http.MethodGet, registrationPath, ""), "mode", "invite")
}
