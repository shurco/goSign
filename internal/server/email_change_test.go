package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

const (
	emailPath  = "/v1/users/me/email"
	changePath = "/v1/auth/change-email"
	changeLink = "/auth/change-email#token="
)

func (a accessApp) requestEmail(t *testing.T, sender auth, password, email string) answer {
	t.Helper()
	return a.send(t, sender, http.MethodPost, emailPath, fmt.Sprintf(`{"password":%q,"new_email":%q}`, password, email))
}

func (a accessApp) confirmEmail(t *testing.T, token string) answer {
	t.Helper()
	return a.send(t, auth{}, http.MethodPost, changePath, tokenBody(token))
}

// email is the address of the user in the database.
func (a accessApp) email(t *testing.T, userID string) string {
	t.Helper()

	user, err := queries.DB.GetUserByID(t.Context(), userID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	return user.Email
}

func TestChangeEmail_ConfirmAndConflict(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	app.exec(t, `UPDATE "user" SET preferred_locale = 'de' WHERE id = $1`, testutil.User1.ID)
	caller, other := app.signIn(t, testutil.User1.Email, "user123"), app.signIn(t, testutil.User1.Email, "user123")
	reset := resetLink(t, testutil.User1.ID)

	assertAnswer(t, "request", app.requestEmail(t, caller.auth(), "user123", "new@example.com"), http.StatusOK, "")
	letter := mail.One(t, "new@example.com")
	token := letter.Link(t, changeLink)
	if letter.Subject != "Bestätigen Sie Ihre neue E-Mail-Adresse" || !strings.Contains(letter.Text, "new@example.com") || !strings.Contains(letter.Text, "24 Stunden") {
		t.Errorf("%q: %s, want the new address and the time in German", letter.Subject, letter.Text)
	}
	if got := app.email(t, testutil.User1.ID); got != testutil.User1.Email {
		t.Errorf("email = %s before the confirmation", got)
	}

	// Somebody has taken the address while the email was on its way.
	app.exec(t, `UPDATE "user" SET email = 'New@Example.com' WHERE id = $1`, testutil.User2.ID)
	before := app.data(t, "")
	assertAnswer(t, "taken", app.confirmEmail(t, token), http.StatusConflict, "email_taken")
	app.assertUnchanged(t, "a taken address", "", before)
	app.exec(t, `UPDATE "user" SET email = $2 WHERE id = $1`, testutil.User2.ID, testutil.User2.Email)
	app.assertAlive(t, "nothing has changed yet", app.signIn(t, testutil.User1.Email, "user123"))

	assertAnswer(t, "confirm", app.confirmEmail(t, token), http.StatusOK, "")
	app.assertEnded(t, "caller", caller)
	app.assertEnded(t, "other", other)
	assertAnswer(t, "old address", app.trySignIn(t, testutil.User1.Email, "user123"), http.StatusBadRequest, "invalid_credentials")
	app.assertAlive(t, "new address", app.signIn(t, "new@example.com", "user123"))
	assertAnswer(t, "second use", app.confirmEmail(t, token), http.StatusBadRequest, "token_invalid")
	assertAnswer(t, "reset link in the old mailbox", app.resetPassword(t, reset, newPassword), http.StatusBadRequest, "token_invalid")

	notice := mail.One(t, testutil.User1.Email)
	if notice.Subject != "Die E-Mail-Adresse Ihres Firmisto-Kontos wurde geändert" {
		t.Errorf("notice = %q", notice.Subject)
	}
	for _, unwanted := range []string{"http://", "https://", "href", "new@example.com"} {
		if strings.Contains(notice.Text+notice.HTML, unwanted) {
			t.Errorf("the notice has %q: %s", unwanted, notice.HTML)
		}
	}
}

func TestChangeEmail_Refused(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	app.exec(t, `UPDATE "user" SET password = '' WHERE id = $1`, testutil.User2.ID) // signed up with Google

	before := app.data(t, "")
	assertAnswer(t, "no mail server", app.requestEmail(t, user, "user123", "new@example.com"), http.StatusServiceUnavailable, "email_not_configured")
	app.assertUnchanged(t, "without a mail server", "", before)
	mail := app.useMail(t)
	before = app.data(t, "")
	for _, r := range []struct {
		sender                      auth
		password, email, code, step string
	}{
		{user, "wrong", "new@example.com", "current_password_invalid", "wrong password"},
		{user, "wrong", testutil.User2.Email, "current_password_invalid", "wrong password, taken address"},
		{user, "", "new@example.com", "validation_failed", "no password"},
		{user, "user123", "new", "validation_failed", "no address"},
		{user, "user123", "USER1@firmisto.local", "validation_failed", "own address"},
		{as(t, testutil.User2, ""), "any", "new@example.com", "password_not_set", "account without a password"},
	} {
		assertAnswer(t, r.step, app.requestEmail(t, r.sender, r.password, r.email), http.StatusBadRequest, r.code)
	}
	assertAnswer(t, "unknown link", app.confirmEmail(t, strings.Repeat("a", 64)), http.StatusBadRequest, "token_invalid")
	assertAnswer(t, "no link", app.confirmEmail(t, ""), http.StatusBadRequest, "validation_failed")
	app.assertUnchanged(t, "refused requests", "", before)
	if sent := mail.Run(t); len(sent) != 0 {
		t.Errorf("emails = %+v, want none", sent)
	}
}

// A user learns nothing about the accounts of others: the job looks for them, not the request.
func TestChangeEmail_SameResponse(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	log := testutil.CaptureLog(t)
	app.exec(t, `UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.AdminUser.ID)
	user := as(t, testutil.User1, "")

	var first string
	for i, r := range []struct {
		email string
		sent  int
	}{{"free@example.com", 1}, {testutil.User2.Email, 0}, {"Admin@firmisto.local", 0}} {
		got := app.requestEmail(t, user, "user123", r.email)
		if first == "" {
			first = got.body
		}
		if got.status != http.StatusOK || got.body != first {
			t.Errorf("%s: %d %s, want 200 %s", r.email, got.status, got.body, first)
		}
		if jobs := app.jobs(t); len(jobs) != i+1 || jobs[i] != (job{"auth.change_email", "queued", "", 0}) {
			t.Errorf("%s: jobs = %+v, want one more", r.email, jobs)
		}
		log.Reset()
		if sent := mail.Run(t); len(sent) != r.sent {
			t.Errorf("%s: emails = %+v, want %d", r.email, sent, r.sent)
		}
		if jobs := app.jobs(t); jobs[i] != (job{"auth.change_email", "done", "", 1}) || log.Len() != 0 {
			t.Errorf("%s: job = %+v, log = %s, want it done without a word", r.email, jobs[i], log)
		}
	}
}

// Who has mistyped the address asks again at once, and the owner of the wrong one can do nothing.
func TestChangeEmail_LastRequestCounts(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	user := as(t, testutil.User1, "")
	request := func(email string) {
		t.Helper()
		assertAnswer(t, email, app.requestEmail(t, user, "user123", email), http.StatusOK, "")
	}

	request("wrong@example.com")
	wrong := mail.One(t, "wrong@example.com").Link(t, changeLink)
	request("right@example.com")
	assertAnswer(t, "the link before", app.confirmEmail(t, wrong), http.StatusBadRequest, "token_invalid")
	right := mail.One(t, "right@example.com").Link(t, changeLink)
	request("Right@example.com") // a double click
	if sent := mail.Run(t); len(sent) != 0 {
		t.Errorf("emails = %+v, want none within a minute", sent)
	}

	// The two kinds of links do not work in place of each other.
	app.assert(t, auth{}, http.MethodPost, verifyPath, tokenBody(right), http.StatusBadRequest, "token_invalid")
	testutil.OpenRegistration(t, app.pool)
	app.signUp(t, "signup@example.com", "")
	verify := mail.One(t, "signup@example.com").Link(t, verifyLink)
	assertAnswer(t, "link of a sign-up", app.confirmEmail(t, verify), http.StatusBadRequest, "token_invalid")

	assertAnswer(t, "the last link", app.confirmEmail(t, right), http.StatusOK, "")
	if got := app.email(t, testutil.User1.ID); got != "right@example.com" {
		t.Errorf("email = %s, want it in lower case", got)
	}
}

// An email that did not go out must not take the link away that the person already has.
func TestChangeEmail_FailedSendKeepsLink(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	request := func() {
		t.Helper()
		assertAnswer(t, "request", app.requestEmail(t, as(t, testutil.User1, ""), "user123", "new@example.com"), http.StatusOK, "")
	}
	request()
	link := mail.One(t, "new@example.com").Link(t, changeLink)
	app.exec(t, `UPDATE job SET created_at = created_at - interval '61 seconds'`)
	request()
	mail.Down(t)
	app.runJobs(t)
	app.assertJob(t, "mail server down", job{"auth.change_email", "queued", app.jobs(t)[0].LastError, 1})

	assertAnswer(t, "the first link", app.confirmEmail(t, link), http.StatusOK, "")
}

func TestChangeEmail_Expired(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	assertAnswer(t, "request", app.requestEmail(t, as(t, testutil.User1, ""), "user123", "new@example.com"), http.StatusOK, "")
	link := mail.One(t, "new@example.com").Link(t, changeLink)
	var left time.Duration
	err := app.pool.QueryRow(t.Context(), `SELECT expires_at - now() FROM email_verification_token WHERE new_email IS NOT NULL`).Scan(&left)
	if err != nil || left > queries.EmailChangeTTL || left < queries.EmailChangeTTL-time.Minute {
		t.Errorf("the link works for %v, %v, want %v", left, err, queries.EmailChangeTTL)
	}

	app.exec(t, `UPDATE email_verification_token SET expires_at = expires_at - interval '24 hours'`)
	assertAnswer(t, "expired link", app.confirmEmail(t, link), http.StatusBadRequest, "token_invalid")
	if got := app.email(t, testutil.User1.ID); got != testutil.User1.Email {
		t.Errorf("email = %s", got)
	}
}

// A new password also stops what somebody with the old one has asked for.
func TestChangeEmail_NewPasswordEndsRequest(t *testing.T) {
	for name, sendFirst := range map[string]bool{"link sent": true, "still in the queue": false} {
		t.Run(name, func(t *testing.T) {
			testutil.UseRedis(t)
			app := newAccessApp(t)
			mail := app.useMail(t)
			assertAnswer(t, "request", app.requestEmail(t, as(t, testutil.User1, ""), "user123", "thief@example.com"), http.StatusOK, "")
			token := strings.Repeat("a", 64)
			if sendFirst {
				token = mail.One(t, "thief@example.com").Link(t, changeLink)
			}
			assertAnswer(t, "reset", app.resetPassword(t, resetLink(t, testutil.User1.ID), newPassword), http.StatusOK, "")

			if sent := mail.Run(t); len(sent) != 0 {
				t.Errorf("emails = %+v, want none", sent)
			}
			assertAnswer(t, "link", app.confirmEmail(t, token), http.StatusBadRequest, "token_invalid")
			if got := app.email(t, testutil.User1.ID); got != testutil.User1.Email {
				t.Errorf("email = %s", got)
			}
		})
	}
}

// The request exists only with its job, and the change only with the notice to the old address.
func TestChangeEmail_SameTransaction(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	assertAnswer(t, "request", app.requestEmail(t, as(t, testutil.User1, ""), "user123", "new@example.com"), http.StatusOK, "")
	token := mail.One(t, "new@example.com").Link(t, changeLink)
	app.exec(t, `ALTER TABLE job ADD CONSTRAINT refuse CHECK (kind = '') NOT VALID`)
	before := app.data(t, "")

	assertAnswer(t, "confirm", app.confirmEmail(t, token), http.StatusInternalServerError, "internal")
	assertAnswer(t, "request", app.requestEmail(t, as(t, testutil.User2, ""), user2Password, "b@example.com"), http.StatusInternalServerError, "internal")
	app.assertUnchanged(t, "requests without a job", "", before)
}

func TestChangeEmail_ConcurrentConfirm(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	assertAnswer(t, "request", app.requestEmail(t, as(t, testutil.User1, ""), "user123", "new@example.com"), http.StatusOK, "")
	token := mail.One(t, "new@example.com").Link(t, changeLink)

	const requests = 3
	release := app.holdUntilWaiting(t, `SELECT 1 FROM "user" WHERE id = $1 FOR UPDATE`, testutil.User1.ID)
	go release(requests)
	if won := atOnce(requests, func(int) int { return app.confirmEmail(t, token).status }); won != 1 {
		t.Errorf("%d requests have used one link, want 1", won)
	}
	mail.One(t, testutil.User1.Email) // one notice
}

// The job has found the user by the old address, and then the address changes: no link for a new
// password may go to the old mailbox.
func TestPasswordResetJob_AddressChanges(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	app.assert(t, auth{}, http.MethodPost, forgotPath, forgotBody(testutil.User1.Email), http.StatusOK, "")

	release := app.holdUntilWaiting(t, `
		UPDATE "user" u SET email = 'moved@example.com'
		FROM (SELECT id FROM "user" WHERE id = $1 FOR UPDATE) l WHERE u.id = l.id
	`, testutil.User1.ID)
	go release(1)
	if sent := mail.Run(t); len(sent) != 0 {
		t.Errorf("emails = %+v, want none", sent)
	}
	var usable int
	if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM password_reset_token WHERE used_at IS NULL`).Scan(&usable); err != nil || usable != 0 {
		t.Errorf("%d links work, %v, want none", usable, err)
	}
}
