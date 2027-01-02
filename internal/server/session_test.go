package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

const newPassword = "BrandNewP@ss1"

// session is what one signed in browser has: the access token and the refresh token of its cookie.
type session struct {
	Access, Refresh string
}

func (s session) auth() auth { return auth{"Authorization", "Bearer " + s.Access} }

// refreshCookie returns the cookie of the session in the answer, nil if there is none.
func refreshCookie(header http.Header) *http.Cookie {
	for _, cookie := range (&http.Response{Header: header}).Cookies() {
		if cookie.Name == middleware.RefreshCookie {
			return cookie
		}
	}
	return nil
}

// sessionFrom reads a sign-in or a refresh. Refresh is empty if the answer has no cookie: the browser
// keeps the one it has.
func sessionFrom(t *testing.T, got answer) session {
	t.Helper()

	var data struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	if err := json.Unmarshal(got.Data, &data); got.status != http.StatusOK || err != nil || data.Access == "" {
		t.Fatalf("no access token in %d %s", got.status, got.body)
	}
	if data.Refresh != "" {
		t.Errorf("the refresh token is in the answer, where a script can read it: %s", got.body)
	}
	s := session{Access: data.Access}
	if cookie := refreshCookie(got.header); cookie != nil {
		s.Refresh = cookie.Value
	}
	return s
}

// with is the session after an answer that has given it another access token, such as a switch.
func (s session) with(t *testing.T, got answer) session {
	t.Helper()

	next := sessionFrom(t, got)
	if next.Refresh == "" {
		next.Refresh = s.Refresh
	}
	return next
}

func (a accessApp) trySignIn(t *testing.T, email, password string) answer {
	t.Helper()
	return a.send(t, auth{}, http.MethodPost, "/v1/auth/signin", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password))
}

func (a accessApp) signIn(t *testing.T, email, password string) session {
	t.Helper()
	return sessionFrom(t, a.trySignIn(t, email, password))
}

// refresh renews a session as a browser does: the cookie is the proof.
func (a accessApp) refresh(t *testing.T, token string, headers ...string) answer {
	t.Helper()
	return a.send(t, auth{}, http.MethodPost, "/v1/auth/refresh", "", append([]string{"Cookie", middleware.RefreshCookie + "=" + token}, headers...)...)
}

func (a accessApp) resetPassword(t *testing.T, link, password string) answer {
	t.Helper()
	return a.send(t, auth{}, http.MethodPost, "/v1/auth/password/reset", fmt.Sprintf(`{"token":%q,"new_password":%q}`, link, password))
}

func resetLink(t *testing.T, userID string) string {
	t.Helper()

	token, err := queries.DB.CreatePasswordResetToken(t.Context(), userID, time.Hour)
	if err != nil {
		t.Fatalf("create reset token: %v", err)
	}
	return token
}

// issue gives User2 a session in the organization, as if they had signed in and switched to it.
func issue(t *testing.T, orgID string) session {
	t.Helper()

	user, err := queries.DB.GetUserByID(t.Context(), testutil.User2.ID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	id := uuid.NewString()
	refresh, _, err := middleware.NewToken(middleware.TokenRefresh, user.ID, "", id)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	opened, err := queries.DB.CreateSession(t.Context(), queries.NewSession{ID: id, User: user, Method: "password", RefreshToken: refresh, TTL: time.Hour})
	if err == nil && orgID != "" {
		opened, err = queries.DB.SwitchSession(t.Context(), orgID, user.ID, id)
	}
	if err != nil {
		t.Fatalf("open session: %v", err)
	}
	access, _, err := middleware.NewToken(middleware.TokenAccess, user.ID, opened, id)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	return session{access, refresh}
}

func assertAnswer(t *testing.T, step string, got answer, wantStatus int, wantCode string) {
	t.Helper()

	if got.status != wantStatus || got.Code != wantCode {
		t.Errorf("%s: %d %s, want %d %q", step, got.status, got.body, wantStatus, wantCode)
	}
}

func (a accessApp) assertAlive(t *testing.T, step string, s session) {
	t.Helper()
	assertAnswer(t, step+": access token", a.send(t, s.auth(), http.MethodGet, "/v1/users/me", ""), http.StatusOK, "")
	assertAnswer(t, step+": refresh token", a.refresh(t, s.Refresh), http.StatusOK, "")
}

func (a accessApp) assertEnded(t *testing.T, step string, s session) {
	t.Helper()
	assertAnswer(t, step+": access token", a.send(t, s.auth(), http.MethodGet, "/v1/users/me", ""), http.StatusUnauthorized, "session_revoked")
	assertAnswer(t, step+": refresh token", a.refresh(t, s.Refresh), http.StatusUnauthorized, "token_invalid")
}

// assertOrganization checks where the session works: the access token says it.
func assertOrganization(t *testing.T, s session, want string) {
	t.Helper()

	claims, err := middleware.ParseToken(s.Access, middleware.TokenAccess)
	if err != nil {
		t.Fatalf("parse access token: %v", err)
	}
	if claims.OrgID != want {
		t.Errorf("organization = %s, want %s", claims.OrgID, want)
	}
}

func TestRefreshNotAcceptedAsAccess(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")

	app.assert(t, auth{"Authorization", "Bearer " + s.Refresh}, http.MethodGet, "/v1/users/me", "", http.StatusUnauthorized, "unauthorized")
}

func TestAccessNotAcceptedAsRefresh(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")

	assertAnswer(t, "refresh with an access token", app.refresh(t, s.Access), http.StatusUnauthorized, "token_invalid")
}

func TestRefresh_KeepsOrganization(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	s := issue(t, org)

	for range 2 {
		s = sessionFrom(t, app.refresh(t, s.Refresh))
		assertOrganization(t, s, org)
	}
}

// A sign-in opens the last organization of the person.
func TestSignIn_NoLastOrganization(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)

	assertOrganization(t, app.signIn(t, testutil.User2.Email, "user234"), testutil.User2.OrganizationID)

	last := app.organization(t, models.OrganizationRoleMember)
	app.exec(t, `UPDATE "user" SET last_organization_id = $1 WHERE id = $2`, last, testutil.User2.ID)
	assertOrganization(t, app.signIn(t, testutil.User2.Email, "user234"), last)
}

// The person goes to the personal organization, not to the last one, where they are still a member.
func TestRefresh_AfterRemovalFallsBack(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	left, archived := app.organization(t, models.OrganizationRoleMember), app.organization(t, models.OrganizationRoleMember)
	inLeft, inArchived := issue(t, left), issue(t, archived)

	last := app.organization(t, models.OrganizationRoleMember)
	app.exec(t, `UPDATE "user" SET last_organization_id = $1 WHERE id = $2`, last, testutil.User2.ID)
	app.exec(t, `DELETE FROM organization_member WHERE organization_id = $1 AND user_id = $2`, left, testutil.User2.ID)
	app.exec(t, `UPDATE organization SET archived_at = now() WHERE id = $1`, archived)

	for _, s := range []session{inLeft, inArchived} {
		s = sessionFrom(t, app.refresh(t, s.Refresh))
		assertOrganization(t, s, testutil.User2.OrganizationID)
		app.assertAlive(t, "personal organization", s)
	}
}

// 401, so that the web app goes to the sign-in page.
func TestRefresh_ArchivedUser(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")

	app.exec(t, `UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.User1.ID)

	app.assertEnded(t, "archived user", s)
}

// atOnce runs do n times in parallel and returns how often it answered 200.
func atOnce(n int, do func(i int) int) int32 {
	start := make(chan struct{})
	var succeeded atomic.Int32
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			if do(i) == http.StatusOK {
				succeeded.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	return succeeded.Load()
}

func TestResetPassword_RevokesAll(t *testing.T) {
	stub := testutil.UseRedis(t)
	app := newAccessApp(t)
	first, second := app.signIn(t, testutil.User1.Email, "user123"), app.signIn(t, testutil.User1.Email, "user123")
	other := app.signIn(t, testutil.User2.Email, "user234")

	// The sessions end in the database, so a failure of Redis cannot keep them alive.
	stub.FailSet(errors.New("redis is down"))
	assertAnswer(t, "reset", app.resetPassword(t, resetLink(t, testutil.User1.ID), newPassword), http.StatusOK, "")
	stub.FailSet(nil)

	app.assertEnded(t, "first session", first)
	app.assertEnded(t, "second session", second)
	app.assertAlive(t, "another user", other)
	app.assertAlive(t, "sign-in right after", app.signIn(t, testutil.User1.Email, newPassword))
}

// One link, and then two links of the same user: the password changes once.
func TestResetPassword_Concurrent(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)

	for name, links := range map[string][]string{
		"one link":  {resetLink(t, testutil.User1.ID)},
		"two links": {resetLink(t, testutil.User2.ID), resetLink(t, testutil.User2.ID)},
	} {
		got := atOnce(8, func(i int) int {
			return app.resetPassword(t, links[i%len(links)], fmt.Sprintf("%s-%d", newPassword, i)).status
		})
		if got != 1 {
			t.Errorf("%s: %d resets succeeded, want 1", name, got)
		}
	}
}

func TestPasswordChange_RevokesOthers(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer) // the password is not a matter of the role
	current, other := issue(t, org), app.signIn(t, testutil.User2.Email, "user234")
	link, foreignLink := resetLink(t, testutil.User2.ID), resetLink(t, testutil.User1.ID)
	change := func(sender auth, currentPassword, password string) answer {
		return app.send(t, sender, http.MethodPost, "/v1/users/me/password", fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, currentPassword, password))
	}

	assertAnswer(t, "wrong password", change(current.auth(), "wrong", newPassword), http.StatusBadRequest, "current_password_invalid")
	assertAnswer(t, "weak password", change(current.auth(), "user234", "short"), http.StatusBadRequest, "validation_failed")
	assertAnswer(t, "no token", change(auth{}, "user234", newPassword), http.StatusUnauthorized, "unauthorized")
	assertAnswer(t, "key", change(app.asKey(t, org), "user234", newPassword), http.StatusForbidden, "forbidden")

	assertAnswer(t, "change", change(current.auth(), "user234", newPassword), http.StatusOK, "")

	app.assertAlive(t, "the session of the change", current)
	app.assertEnded(t, "other session", other)
	assertAnswer(t, "old password", app.trySignIn(t, testutil.User2.Email, "user234"), http.StatusBadRequest, "invalid_credentials")
	app.assertAlive(t, "new password", app.signIn(t, testutil.User2.Email, newPassword))

	// Who has an old link must not undo the change.
	assertAnswer(t, "reset link from before the change", app.resetPassword(t, link, "AnotherP@ss1"), http.StatusBadRequest, "token_invalid")
	assertAnswer(t, "reset link of another user", app.resetPassword(t, foreignLink, "AnotherP@ss1"), http.StatusOK, "")
}

// The web app tells the errors of signing in apart by these codes.
func TestAuth_ErrorCodes(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t) // without email settings
	testutil.OpenRegistration(t, app.pool)
	app.exec(t, `UPDATE "user" SET email_verified = false WHERE id = $1`, testutil.User2.ID)
	unknown := strings.Repeat("a", 64)

	for _, r := range []struct {
		path, body string
		wantStatus int
		wantCode   string
	}{
		{"signin", `{"email":"user1@firmisto.local","password":"wrong"}`, http.StatusBadRequest, "invalid_credentials"},
		{"signin", `{"email":"nobody@firmisto.local","password":"wrong"}`, http.StatusBadRequest, "invalid_credentials"},
		{"signin", `{"email":"user2@firmisto.local","password":"user234"}`, http.StatusServiceUnavailable, "email_not_configured"},
		{"signup", `{"email":"new@example.com","password":"SecureP@ss1","first_name":"New","last_name":"User"}`, http.StatusServiceUnavailable, "email_not_configured"},
		{"password/forgot", `{"email":"user1@firmisto.local"}`, http.StatusServiceUnavailable, "email_not_configured"},
		{"password/reset", `{"token":"` + unknown + `","new_password":"SecureP@ss1"}`, http.StatusBadRequest, "token_invalid"},
		{"refresh", `{}`, http.StatusUnauthorized, "token_invalid"}, // without a cookie
	} {
		app.assert(t, auth{}, http.MethodPost, "/v1/auth/"+r.path, r.body, r.wantStatus, r.wantCode)
	}
	app.assert(t, auth{}, http.MethodPost, verifyPath, tokenBody(unknown), http.StatusBadRequest, "token_invalid")
}

// An invitation stores the address in lower case, so two spellings of it must not be two people.
func TestAccount_AddressCase(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	testutil.OpenRegistration(t, app.pool)
	signUp := func(email string) answer {
		return app.send(t, auth{}, http.MethodPost, "/v1/auth/signup", `{"email":"`+email+`","password":"SecureP@ss1","first_name":"New","last_name":"User"}`)
	}

	if got := signUp("Ann@Example.com"); got.status != http.StatusOK {
		t.Fatalf("sign up: %d %s", got.status, got.body)
	}
	for _, email := range []string{"ann@example.com", "Ann@Example.com", "USER1@firmisto.local"} {
		if got := signUp(email); got.status != http.StatusBadRequest || got.Code != "email_taken" {
			t.Errorf("sign up as %s: %d %s, want email_taken", email, got.status, got.body)
		}
	}
	app.exec(t, `UPDATE "user" SET email_verified = true WHERE email = 'ann@example.com'`) // stored in lower case
	for _, email := range []string{"Ann@Example.com", "ann@example.com", "ANN@EXAMPLE.COM"} {
		app.signIn(t, email, "SecureP@ss1")
	}
	app.assert(t, auth{}, http.MethodPost, "/v1/auth/password/forgot", `{"email":"ann@example.COM"}`, http.StatusOK, "")
	if got := mail.One(t, "ann@example.com"); got.Subject != "Reset your password" {
		t.Errorf("email %q, want the link for a new password", got.Subject)
	}

	// An archived user keeps the address.
	app.exec(t, `UPDATE "user" SET archived_at = now() WHERE email = 'ann@example.com'`)
	if got := signUp("ann@example.com"); got.status != http.StatusBadRequest || got.Code != "email_taken" {
		t.Errorf("sign up as an archived user: %d %s, want email_taken", got.status, got.body)
	}

	var taken atomic.Int32
	won := atOnce(6, func(i int) int {
		got := signUp([]string{"race@example.com", "Race@example.com", "RACE@example.com"}[i%3])
		if got.Code == "email_taken" {
			taken.Add(1)
		}
		return got.status
	})
	if won != 1 || taken.Load() != 5 {
		t.Errorf("sign-ups at once: %d won, %d got email_taken, want 1 and 5", won, taken.Load())
	}
}
