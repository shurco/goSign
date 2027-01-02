package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
)

const (
	forgotPath  = "/v1/auth/password/forgot"
	verifyPath  = "/v1/auth/verify-email"
	verifyLink  = "/auth/verify-email#token="
	resetLinkTo = "/auth/password/reset#token="
	inviteLink  = "/invite#token="
)

func forgotBody(email string) string { return fmt.Sprintf(`{"email":%q}`, email) }

// job is a row of the queue.
type job struct {
	Kind, Status, LastError string
	Attempts                int
}

// jobs returns the emails and SMS of the queue. webhook_test.go has the tests of the webhooks.
func (a accessApp) jobs(t *testing.T) []job {
	t.Helper()

	var jobs []job
	if err := a.pool.QueryRow(t.Context(), `
		SELECT COALESCE(jsonb_agg(jsonb_build_object('Kind', kind, 'Status', status, 'LastError', COALESCE(last_error, ''), 'Attempts', attempts) ORDER BY created_at), '[]') FROM job
		WHERE kind NOT LIKE 'webhook.%' AND kind NOT IN ('document.seal', 'document.expire', 'signer.remind')
	`).Scan(&jobs); err != nil {
		t.Fatalf("read jobs: %v", err)
	}
	return jobs
}

func (a accessApp) assertJob(t *testing.T, step string, want job) {
	t.Helper()

	if got := a.jobs(t); len(got) != 1 || got[0] != want {
		t.Errorf("%s: jobs = %+v, want %+v", step, got, want)
	}
}

// The web app must not say that a link is on its way when the server has put none into the queue.
func TestAuthMail_UnverifiedSignIn(t *testing.T) {
	testutil.NewTestRedis(t)
	app := newAccessApp(t) // without email settings
	app.exec(t, `UPDATE "user" SET email_verified = false WHERE id = $1`, testutil.User2.ID)
	signIn := func() answer { return app.trySignIn(t, testutil.User2.Email, "user234") }

	assertAnswer(t, "no mail server", signIn(), http.StatusServiceUnavailable, "email_not_configured")
	app.useMail(t)
	for range 5 { // links of one address in an hour
		got := signIn()
		assertAnswer(t, "link", got, http.StatusBadRequest, "email_not_verified")
		if len(got.Data) != 0 {
			t.Errorf("link: data = %s, want none", got.Data)
		}
	}
	got := signIn()
	assertAnswer(t, "limit used up", got, http.StatusBadRequest, "email_not_verified")
	if string(got.Data) != `{"sent":false}` {
		t.Errorf("limit used up: data = %s, want sent false", got.Data)
	}
}

func TestAuthMail_SMTPDownThenUp(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	mail.Down(t)

	testutil.OpenRegistration(t, app.pool)
	got := app.signUp(t, "new@example.com", "")
	if got.status != http.StatusOK || !strings.Contains(got.body, "Please check your email") {
		t.Fatalf("sign up: %d %s, want 200 while the mail server is down", got.status, got.body)
	}
	if sent := mail.Run(t); len(sent) != 0 {
		t.Fatalf("emails = %+v, want none", sent)
	}
	app.assertJob(t, "down", job{"auth.verify_email", "queued", app.jobs(t)[0].LastError, 1})

	mail.Up(t)
	if sent := mail.Run(t); len(sent) != 0 {
		t.Errorf("emails = %+v before the time of the second attempt", sent)
	}
	sent := mail.RunIn(t, time.Minute)
	if len(sent) != 1 || sent[0].To != "new@example.com" || sent[0].Subject != "Verify your email address" {
		t.Fatalf("emails = %+v, want one to verify the address", sent)
	}
	app.assertJob(t, "up", job{"auth.verify_email", "done", app.jobs(t)[0].LastError, 2})

	// The link of the first attempt was not delivered, so it does not work.
	var usable int
	if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM email_verification_token WHERE used_at IS NULL`).Scan(&usable); err != nil || usable != 1 {
		t.Errorf("%d links work, %v, want 1", usable, err)
	}
	app.assert(t, auth{}, http.MethodPost, verifyPath, tokenBody(sent[0].Link(t, verifyLink)), http.StatusOK, "")
	app.signIn(t, "new@example.com", "SecureP@ss1")
}

// Tokens are in the emails and nowhere else, also when the mail server quotes the message.
func TestAuthMail_TokenNotInPayload(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	log := testutil.CaptureLog(t)
	mail := mailbox.Use(t, app.pool, &testutil.SMTPServer{Replies: map[string]string{"RCPT": "250 ok"}})
	org := app.organization(t, models.OrganizationRoleMember)

	testutil.OpenRegistration(t, app.pool)
	app.signUp(t, "new@example.com", "")
	app.assert(t, auth{}, http.MethodPost, forgotPath, forgotBody(testutil.User1.Email), http.StatusOK, "")
	app.assert(t, as(t, testutil.User1, org), http.MethodPost, invitePath, inviteBody("a@example.com", "member"), http.StatusCreated, "")
	assertAnswer(t, "change of email", app.requestEmail(t, as(t, testutil.User2, ""), user2Password, "moved@example.com"), http.StatusOK, "")

	paths := map[string]string{"new@example.com": verifyLink, testutil.User1.Email: resetLinkTo, "a@example.com": inviteLink, "moved@example.com": changeLink}
	sent := mail.Run(t)
	if len(sent) != len(paths) {
		t.Fatalf("emails = %+v, want %d", sent, len(paths))
	}
	for _, m := range sent {
		token := m.Link(t, paths[m.To])
		for table, content := range app.data(t, token) {
			if content != "" {
				t.Errorf("%s: the table %s has the token: %s", m.Subject, table, content)
			}
		}
		if strings.Contains(log.String(), token) {
			t.Errorf("%s: the log has the token", m.Subject)
		}
	}
	if strings.Contains(log.String(), "new@example.com") {
		t.Errorf("the log has the address of a new user: %s", log)
	}
	if jobs := app.data(t, "")["job"]; strings.Contains(jobs, mailbox.AppURL) || strings.Contains(jobs, "SecureP@ss1") || strings.Contains(jobs, user2Password) {
		t.Errorf("jobs = %s, want no link and no password", jobs)
	}
}

// Nobody learns from the answer, its time or a later request who has an account.
func TestForgot_SameResponse(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	log := testutil.CaptureLog(t)
	app.exec(t, `UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.User2.ID)

	addresses := []string{testutil.User1.Email, "nobody@example.com", testutil.User2.Email}
	var first string
	for i, email := range addresses {
		for range 2 {
			got := app.send(t, auth{}, http.MethodPost, forgotPath, forgotBody(email))
			if first == "" {
				first = got.body
			}
			if got.status != http.StatusOK || got.body != first {
				t.Errorf("%s: %d %s, want 200 %s", email, got.status, got.body, first)
			}
		}
		// The request does the same for everybody: it adds one job and reads no user.
		jobs := app.jobs(t)
		if len(jobs) != i+1 || jobs[i] != (job{"auth.password_reset", "queued", "", 0}) {
			t.Errorf("%s: jobs = %+v, want one more", email, jobs)
		}
	}

	// The search for the user is in the job.
	log.Reset()
	mail.One(t, testutil.User1.Email).Link(t, resetLinkTo)
	for i, got := range app.jobs(t) {
		if got != (job{"auth.password_reset", "done", "", 1}) {
			t.Errorf("%s: job = %+v, want it done at the first attempt", addresses[i], got)
		}
	}
	if log.Len() != 0 {
		t.Errorf("log = %s, want nothing about who exists", log)
	}

	app.exec(t, `UPDATE job SET created_at = created_at - interval '61 seconds'`)
	app.assert(t, auth{}, http.MethodPost, forgotPath, forgotBody("USER1@firmisto.local"), http.StatusOK, "")
	mail.One(t, testutil.User1.Email)
}

func TestInviteJob_SkipsRevoked(t *testing.T) {
	for name, change := range map[string]string{
		"revoked":               "",
		"accepted":              `UPDATE organization_invitation SET accepted_at = now()`,
		"expired":               `UPDATE organization_invitation SET expires_at = now()`,
		"organization archived": `UPDATE organization SET archived_at = now() WHERE personal_user_id IS NULL`,
	} {
		t.Run(name, func(t *testing.T) {
			app, mail, _, owner := inviteStand(t)
			got := app.send(t, owner, http.MethodPost, invitePath, inviteBody("new@example.com", "member"))
			if change != "" {
				app.exec(t, change)
			} else {
				var data struct{ Invitation models.OrganizationInvitation }
				if err := json.Unmarshal(got.Data, &data); err != nil {
					t.Fatalf("invite: %d %s", got.status, got.body)
				}
				app.assert(t, owner, http.MethodDelete, invitePath+"/"+data.Invitation.ID, "", http.StatusOK, "")
			}
			if sent := mail.Run(t); len(sent) != 0 {
				t.Errorf("emails = %+v, want none", sent)
			}
			app.assertJob(t, name, job{"org.invite", "done", "", 1})
		})
	}
}

// A person gets the emails in the own language, and an invited one in that of the organization.
func TestAuthMail_Language(t *testing.T) {
	app, mail, org, owner := inviteStand(t)
	app.exec(t, `UPDATE "user" SET preferred_locale = 'de' WHERE id = $1`, testutil.User1.ID)
	app.exec(t, `UPDATE organization SET locale = 'ru' WHERE id = $1`, org)

	app.assert(t, auth{}, http.MethodPost, forgotPath, forgotBody(testutil.User1.Email), http.StatusOK, "")
	if got := mail.One(t, testutil.User1.Email); got.Subject != "Setzen Sie Ihr Passwort zurück" {
		t.Errorf("reset: %q", got.Subject)
	}
	app.assert(t, owner, http.MethodPost, invitePath, inviteBody("new@example.com", "member"), http.StatusCreated, "")
	if got := mail.One(t, "new@example.com"); got.Subject != "Приглашение в Acme" {
		t.Errorf("invitation: %q", got.Subject)
	}
}

// Who has verified the address meanwhile, or is gone, gets no email.
func TestVerifyJob_Skips(t *testing.T) {
	for name, change := range map[string]string{
		"verified": `UPDATE "user" SET email_verified = true WHERE email = 'new@example.com'`,
		"archived": `UPDATE "user" SET archived_at = now() WHERE email = 'new@example.com'`,
	} {
		t.Run(name, func(t *testing.T) {
			testutil.UseRedis(t)
			app := newAccessApp(t)
			mail := app.useMail(t)
			testutil.OpenRegistration(t, app.pool)
			app.signUp(t, "new@example.com", "")
			app.exec(t, change)
			if sent := mail.Run(t); len(sent) != 0 {
				t.Errorf("emails = %+v, want none", sent)
			}
			app.assertJob(t, name, job{"auth.verify_email", "done", "", 1})
		})
	}
}

// A mailbox that does not exist gets no second attempt, and what the mail server says is not kept.
func TestMailJob_PermanentFailure(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	log := testutil.CaptureLog(t)
	mail := mailbox.Use(t, app.pool, &testutil.SMTPServer{Replies: map[string]string{"END": "554 rejected: https://app.example.com/quoted"}})

	testutil.OpenRegistration(t, app.pool)
	app.signUp(t, "new@example.com", "")
	mail.Run(t)
	app.assertJob(t, "refused", job{"auth.verify_email", "dead", "mail: send: the server answered 554", 1})
	var usable int
	if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM email_verification_token WHERE used_at IS NULL`).Scan(&usable); err != nil || usable != 0 {
		t.Errorf("%d links work, %v, want none", usable, err)
	}
	if strings.Contains(log.String(), "quoted") {
		t.Errorf("log = %s, want it without the words of the server", log)
	}
}

// An account and an invitation exist only together with their jobs.
func TestAuthMail_SameTransaction(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	app.useMail(t)
	testutil.OpenRegistration(t, app.pool)
	org := app.organization(t, models.OrganizationRoleMember)
	app.exec(t, `ALTER TABLE job ADD CONSTRAINT refuse CHECK (kind = '')`)
	before := app.data(t, "")

	app.assert(t, auth{}, http.MethodPost, "/v1/auth/signup", `{"email":"new@example.com","password":"SecureP@ss1","first_name":"New","last_name":"User"}`, http.StatusInternalServerError, "internal")
	app.assert(t, as(t, testutil.User1, org), http.MethodPost, invitePath, inviteBody("a@example.com", "member"), http.StatusInternalServerError, "internal")
	app.assertUnchanged(t, "requests without a job", "", before)
}
