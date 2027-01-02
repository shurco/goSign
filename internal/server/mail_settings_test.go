package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

const (
	hideSettings = `ALTER TABLE setting RENAME TO setting_hidden`
	showSettings = `ALTER TABLE setting_hidden RENAME TO setting`
)

// brokenSettings are the ways in which nobody knows whether messages can be sent. Each one has a
// statement that repairs what a new save of the settings does not.
var brokenSettings = map[string]struct{ broken, repaired string }{
	"the read fails": {hideSettings, showSettings},
	"unreadable secrets": {`UPDATE setting SET value = value || CASE key
		WHEN 'smtp' THEN '{"smtp_tls":"starttls","smtp_auth":"plain","smtp_user":"u","smtp_pass":"not-encrypted"}'::jsonb
		ELSE '{"twilio_auth_token":"not-encrypted"}'::jsonb END WHERE key IN ('smtp', 'sms')`, `SELECT 1`},
}

// Nothing queues these messages later, and neither a signature nor the file depends on the mail settings.
func TestComplete_SettingsBroken(t *testing.T) {
	for name, state := range brokenSettings {
		t.Run(name, func(t *testing.T) {
			useFixtureFiles(t)
			app := newAccessApp(t)
			doc := app.newContacts(t)
			mail, sms := app.useMail(t), app.useSMS(t)
			app.exec(t, state.broken)
			app.signAll(t, doc)
			app.runJobs(t) // makes the file, or waits until the settings of the storage can be read

			app.exec(t, state.repaired)
			mail.Up(t)
			app.saveSMS(t)
			app.assertRecipients(t, name, mail.RunIn(t, time.Minute), "0@example.com", "1@example.com", "2@example.com")
			if len(sms.texts) != 1 {
				t.Errorf("%d SMS, want one", len(sms.texts))
			}
		})
	}
}

func TestUpdateSigner_SettingsBroken(t *testing.T) {
	for name, state := range brokenSettings {
		t.Run(name, func(t *testing.T) {
			useFixtureFiles(t)
			app := newAccessApp(t)
			mail := app.useMail(t)
			doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
			app.exec(t, state.broken)
			if got := app.sign(t, doc.Links[0].Slug, "identify"); got.status != http.StatusOK {
				t.Fatalf("update: %d %s", got.status, got.body)
			}
			app.exec(t, state.repaired)
			mail.Up(t)
			mail.One(t, "signer@example.com")
		})
	}
}

// "Not configured" sends the person to the administrator, who would find nothing wrong.
func TestMailRequests_SettingsBroken(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	app.useMail(t)
	testutil.OpenRegistration(t, app.pool)
	admin := as(t, testutil.AdminUser, "")
	template := app.newContract(t, admin, "ann")
	draft := app.newPaper(t, admin, template, false, mailSigner("ann"))
	sent := app.newPaper(t, admin, template, true, mailSigner("ann"))
	org := app.organization(t, models.OrganizationRoleMember)
	requests := []struct {
		sender     auth
		path, body string
	}{
		{auth{}, "/v1/auth/signup", `{"email":"new@example.com","password":"SecureP@ss1","first_name":"A","last_name":"B"}`},
		{auth{}, forgotPath, forgotBody(testutil.User1.Email)},
		{as(t, testutil.User1, org), invitePath, inviteBody("a@example.com", "member")},
		{admin, "/v1/documents", `{"template_id":"` + template + `","send":true,"signers":[` + mailSigner("ann") + `]}`},
		{admin, "/v1/documents/" + draft.ID + "/send", ""},
		{admin, "/v1/documents/" + sent.ID + "/remind", ""},
	}
	before := app.data(t, "")
	for _, step := range []struct {
		statement string
		status    int
		code      string
	}{
		{hideSettings, http.StatusInternalServerError, "internal"},
		{showSettings + `; ` + brokenSettings["unreadable secrets"].broken, http.StatusServiceUnavailable, "email_not_configured"},
	} {
		app.exec(t, step.statement)
		for _, r := range requests {
			app.assert(t, r.sender, http.MethodPost, r.path, r.body, step.status, step.code)
		}
	}
	delete(before, "setting")
	app.assertUnchanged(t, "refused", "", before)
}

func TestMailReady_UnreadableSecret(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	app.exec(t, brokenSettings["unreadable secrets"].broken)
	if ready, err := mail.Ready(t.Context()); ready || !errors.Is(err, queries.ErrSecretUnreadable) {
		t.Errorf("Ready() = %t, %v, want ErrSecretUnreadable", ready, err)
	}
	// A server without a sign-in does not need the password.
	app.exec(t, `UPDATE setting SET value = value || '{"smtp_auth":"none"}' WHERE key = 'smtp'`)
	if ready, err := mail.Ready(t.Context()); !ready || err != nil {
		t.Errorf("no sign-in: Ready() = %t, %v, want true", ready, err)
	}
}

// A corrected address gets its email at once, also right after an email to the wrong one.
func TestUpdateSigner_NewAddressWithinAMinute(t *testing.T) {
	app := newAccessApp(t)
	mail := app.useMail(t)
	key := app.asKey(t, testutil.User1.OrganizationID)
	doc := app.newLinks(t, key, app.newSignable(t, key), "", `{"email":"wrong@example.com"}`) // without a name both can be changed
	mail.One(t, "wrong@example.com")

	app.assert(t, auth{}, http.MethodPost, "/v1/sign/"+doc.Links[0].Slug+"/identify", `{"name":"Ann","email":"right@example.com"}`, http.StatusOK, "")
	mail.One(t, "right@example.com")
	if jobs := app.data(t, "")["job"]; strings.Contains(jobs, "@") {
		t.Errorf("jobs = %s, want no address", jobs)
	}
}
