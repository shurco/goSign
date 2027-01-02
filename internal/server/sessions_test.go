package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

const sessionsPath = "/v1/users/me/sessions"

// listSessions returns the sessions that the sender sees, without the one that the test database has
// for every user of the fixtures.
func (a accessApp) listSessions(t *testing.T, s session) []models.Session {
	t.Helper()

	got := a.send(t, s.auth(), http.MethodGet, sessionsPath, "")
	var page struct {
		Items []models.Session `json:"items"`
	}
	if err := json.Unmarshal(got.Data, &page); got.status != http.StatusOK || err != nil {
		t.Fatalf("list sessions: %d %s", got.status, got.body)
	}
	fixtures := []string{testutil.User1.ID, testutil.User2.ID, testutil.AdminUser.ID}
	return slices.DeleteFunc(page.Items, func(s models.Session) bool { return slices.Contains(fixtures, s.ID) })
}

func sessionID(t *testing.T, s session) string {
	t.Helper()

	claims, err := middleware.ParseToken(s.Access, middleware.TokenAccess)
	if err != nil {
		t.Fatalf("parse access token: %v", err)
	}
	return claims.SessionID
}

// age moves the last renewal of the session back past the time in which the token before it is good.
func (a accessApp) ageRenewal(t *testing.T, s session) {
	t.Helper()
	a.exec(t, `UPDATE session SET last_seen_at = now() - interval '31 seconds' WHERE id = $1`, sessionID(t, s))
}

func TestSignIn_Cookie(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)

	for appURL, secure := range map[string]bool{"https://app.example.com": true, "http://app.example.com": false} {
		previous := config.Data().AppURL
		config.Data().AppURL = appURL
		t.Cleanup(func() { config.Data().AppURL = previous })

		got := app.trySignIn(t, testutil.User1.Email, "user123")
		cookie := refreshCookie(got.header)
		if cookie == nil {
			t.Fatalf("no cookie: %d %s", got.status, got.body)
		}
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Secure != secure || cookie.Path != "/v1" {
			t.Errorf("%s: cookie = %+v", appURL, cookie)
		}
		if left := time.Until(cookie.Expires); left < 6*24*time.Hour || left > 7*24*time.Hour {
			t.Errorf("%s: the cookie lives %s, want 7 days", appURL, left)
		}
	}
}

// A closed session does not make the next request, with the access token that is still good.
func TestSession_RevokeImmediate(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mine, other := app.signIn(t, testutil.User1.Email, "user123"), app.signIn(t, testutil.User1.Email, "user123")
	app.assert(t, other.auth(), http.MethodGet, "/v1/users/me", "", http.StatusOK, "")

	app.assert(t, mine.auth(), http.MethodDelete, sessionsPath+"/"+sessionID(t, other), "", http.StatusOK, "")

	app.assertEnded(t, "closed session", other)
	app.assertAlive(t, "the session that has closed it", mine)
	app.assert(t, mine.auth(), http.MethodDelete, sessionsPath+"/"+sessionID(t, other), "", http.StatusNotFound, "not_found")
}

func TestSessions_ListAndCloseOthers(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	first := sessionFrom(t, app.send(t, auth{}, http.MethodPost, "/v1/auth/signin",
		`{"email":"`+testutil.User1.Email+`","password":"user123"}`, "User-Agent", "First/1.0"))
	second := app.signIn(t, testutil.User1.Email, "user123")

	sessions := app.listSessions(t, second)

	if len(sessions) != 2 || sessions[0].ID != sessionID(t, second) || !sessions[0].Current || sessions[1].Current {
		t.Fatalf("sessions = %+v, want the current one first and one more", sessions)
	}
	if s := sessions[1]; s.UserAgent != "First/1.0" || s.Method != "password" || s.IP == "" || s.CreatedAt.IsZero() {
		t.Errorf("session = %+v, want its browser, method, address and time", s)
	}

	// A renewal counts as a use.
	first = sessionFrom(t, app.refresh(t, first.Refresh))
	if sessions := app.listSessions(t, second); sessions[0].ID != sessionID(t, first) {
		t.Errorf("sessions = %+v, want the renewed one first", sessions)
	}

	app.assert(t, second.auth(), http.MethodDelete, sessionsPath, "", http.StatusOK, "")
	app.assertEnded(t, "other session", first)
	if left := app.listSessions(t, second); len(left) != 1 || !left[0].Current {
		t.Errorf("sessions = %+v, want the current one", left)
	}
}

// Another user learns nothing about a session and cannot close it.
func TestSessions_ForeignUser404(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	owner, stranger := app.signIn(t, testutil.User1.Email, "user123"), app.signIn(t, testutil.User2.Email, user2Password)

	app.assert(t, stranger.auth(), http.MethodDelete, sessionsPath+"/"+sessionID(t, owner), "", http.StatusNotFound, "not_found")
	app.assert(t, stranger.auth(), http.MethodDelete, sessionsPath, "", http.StatusOK, "")

	app.assertAlive(t, "session of the other user", owner)
	for _, s := range app.listSessions(t, stranger) {
		if s.ID == sessionID(t, owner) {
			t.Errorf("the list shows the session of another user: %+v", s)
		}
	}
	app.assert(t, app.asKey(t, testutil.User1.OrganizationID), http.MethodGet, sessionsPath, "", http.StatusForbidden, "forbidden")
}

// A token that was replaced is a stolen one, or a copy of it: the session ends for both.
func TestRotate_ReuseRevokes(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	first := app.signIn(t, testutil.User1.Email, "user123")
	second := sessionFrom(t, app.refresh(t, first.Refresh))
	app.ageRenewal(t, second)

	assertAnswer(t, "used token", app.refresh(t, first.Refresh), http.StatusUnauthorized, "token_invalid")
	app.assertEnded(t, "the session with the current token", second)

	// Two renewals ago counts at once: only the token just replaced has the grace.
	first = app.signIn(t, testutil.User1.Email, "user123")
	second = sessionFrom(t, app.refresh(t, first.Refresh))
	third := sessionFrom(t, app.refresh(t, second.Refresh))
	assertAnswer(t, "older token", app.refresh(t, first.Refresh), http.StatusUnauthorized, "token_invalid")
	app.assertEnded(t, "the session after an older token", third)
}

// Tabs share one cookie and renew at the same moment. All of them go on, and one of them renews it.
func TestRotate_TwoTabs(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")
	cookies := make(chan string, 8)

	succeeded := atOnce(8, func(int) int {
		got := app.refresh(t, s.Refresh)
		if cookie := refreshCookie(got.header); cookie != nil {
			cookies <- cookie.Value
		}
		return got.status
	})

	if succeeded != 8 || len(cookies) != 1 {
		t.Fatalf("%d refreshes succeeded and %d renewed the cookie, want 8 and 1", succeeded, len(cookies))
	}
	app.assertAlive(t, "the renewed cookie", session{Access: s.Access, Refresh: <-cookies})
}

func TestRefresh_Expired(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")

	app.exec(t, `UPDATE session SET expires_at = now() WHERE id = $1`, sessionID(t, s))

	app.assertEnded(t, "expired session", s)
}

// The cookie goes with a request of any page of the same site, so the server looks where it is from.
func TestRefresh_ForeignOriginRejected(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s := app.signIn(t, testutil.User1.Email, "user123")
	signIn := `{"email":"` + testutil.User1.Email + `","password":"user123"}`
	cookie := middleware.RefreshCookie + "=" + s.Refresh

	for _, origin := range []string{"https://evil.example", "https://sub.example.com", "null"} {
		for path, body := range map[string]string{"/v1/auth/refresh": "", "/v1/auth/signout": "", "/v1/auth/signin": signIn} {
			got := app.send(t, auth{}, http.MethodPost, path, body, "Cookie", cookie, "Origin", origin)
			assertAnswer(t, origin+" "+path, got, http.StatusForbidden, "forbidden")
			if refreshCookie(got.header) != nil {
				t.Errorf("%s %s: the refused request has set a cookie", origin, path)
			}
		}
	}
	// The host of the request, and the configured address of the app.
	s = sessionFrom(t, app.refresh(t, s.Refresh, "Origin", "http://example.com"))
	previous := config.Data().AppURL
	config.Data().AppURL = "https://app.example.com"
	t.Cleanup(func() { config.Data().AppURL = previous })
	sessionFrom(t, app.refresh(t, s.Refresh, "Origin", "https://app.example.com"))
}

// Signing out needs no access token, which may have expired, and ends that session only.
func TestSignOut_EndsSession(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	s, other := app.signIn(t, testutil.User1.Email, "user123"), app.signIn(t, testutil.User1.Email, "user123")

	got := app.send(t, auth{}, http.MethodPost, "/v1/auth/signout", "", "Cookie", middleware.RefreshCookie+"="+s.Refresh)

	assertAnswer(t, "sign-out", got, http.StatusOK, "")
	if cookie := refreshCookie(got.header); cookie == nil || cookie.Value != "" || cookie.Expires.After(time.Now()) {
		t.Errorf("cookie = %+v, want it taken away", cookie)
	}
	app.assertEnded(t, "signed out", s)
	app.assertAlive(t, "other session", other)
	assertAnswer(t, "without a cookie", app.send(t, auth{}, http.MethodPost, "/v1/auth/signout", ""), http.StatusOK, "")
}

// The city of a session is there only while the geolocation database knows the address.
func TestSessions_City(t *testing.T) {
	testutil.UseRedis(t)
	useDataDir(t)

	for want, worker := range map[string]*places{"Paris": {}, "": nil} {
		d := testDeps(t)
		if worker != nil {
			d.worker = worker
		}
		app := accessApp{App: newApp(d), pool: d.pool}
		app.signIn(t, testutil.User1.Email, "user123")
		s := app.signIn(t, testutil.User1.Email, "user123")

		sessions := app.listSessions(t, s)
		if len(sessions) != 2 {
			t.Fatalf("sessions = %+v, want two", sessions)
		}
		for _, got := range sessions {
			if got.City != want {
				t.Errorf("city = %q, want %q", got.City, want)
			}
		}
	}
}

// A sign-in replaces the cookie, so the session it named would stay open with nobody to see it used.
func TestSignIn_ClosesSessionOfCookie(t *testing.T) {
	app := newAccessApp(t)
	before := app.signIn(t, testutil.User1.Email, "user123")

	after := sessionFrom(t, app.send(t, auth{}, http.MethodPost, "/v1/auth/signin",
		fmt.Sprintf(`{"email":%q,"password":"user123"}`, testutil.User1.Email), "Cookie", middleware.RefreshCookie+"="+before.Refresh))
	app.assertAlive(t, "the new session", after)
	assertAnswer(t, "the replaced session", app.refresh(t, before.Refresh), http.StatusUnauthorized, "token_invalid")
}
