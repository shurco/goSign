package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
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

// Nothing queues these messages later, and a signature does not depend on the mail settings.
func TestComplete_SettingsBroken(t *testing.T) {
	for name, state := range brokenSettings {
		t.Run(name, func(t *testing.T) {
			app := newAccessApp(t)
			mail, sms := app.useMail(t), app.useSMS(t)
			doc := app.newMailedDocument(t, models.SigningModeParallel)
			app.exec(t, `UPDATE submitter SET phone = '+15550101' WHERE id = $1`, doc.Links[0].ID)
			app.exec(t, state.broken)

			log := testutil.CaptureLog(t)
			for _, signer := range doc.Links {
				if strings.Contains(log.String(), "queued anyway") {
					t.Errorf("the log warns before the last signature: %s", log)
				}
				if got := app.sign(t, signer.Slug, "complete"); got.status != http.StatusOK {
					t.Fatalf("complete: %d %s", got.status, got.body)
				}
			}

			if got := strings.Count(log.String(), "queued anyway"); got != 1 {
				t.Errorf("%d warnings, want one: %s", got, log)
			}

			app.exec(t, state.repaired)
			mail.Up(t)
			app.saveSMS(t)
			app.assertRecipients(t, name, mail.Run(t), "0@example.com", "1@example.com", "2@example.com")
			if len(sms.texts) != 1 {
				t.Errorf("%d SMS, want one", len(sms.texts))
			}
		})
	}
}

func TestUpdateSigner_SettingsBroken(t *testing.T) {
	for name, state := range brokenSettings {
		t.Run(name, func(t *testing.T) {
			app := newAccessApp(t)
			mail := app.useMail(t)
			doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
			app.exec(t, state.broken)
			if got := app.sign(t, doc.Links[0].Slug, "update"); got.status != http.StatusOK {
				t.Fatalf("update: %d %s", got.status, got.body)
			}
			app.exec(t, state.repaired)
			mail.Up(t)
			mail.One(t, "signer@example.com")
		})
	}
}

// Without a mail server and Twilio a finished document tells nobody. The log says so once.
func TestComplete_LogsSkippedSigners(t *testing.T) {
	app := newAccessApp(t)
	log := testutil.CaptureLog(t)
	doc := app.newMailedDocument(t, models.SigningModeParallel)
	app.exec(t, `UPDATE submitter SET phone = '+15550101' WHERE id = $1`, doc.Links[0].ID)
	for i, signer := range doc.Links {
		if log.Len() != 0 {
			t.Errorf("log before signature %d = %s", i, log)
		}
		app.sign(t, signer.Slug, "complete")
	}

	line := log.String()
	if strings.Count(line, "\n") != 1 || !strings.Contains(line, doc.ID) || !strings.Contains(line, `"signers":3`) {
		t.Errorf("log = %s, want one line with the document and three signers", line)
	}
	if strings.Contains(line, "@") || strings.Contains(line, "+1555") || strings.Contains(line, doc.Links[0].Slug) {
		t.Errorf("log = %s, want no address and no link", line)
	}

	// Who has given no address expects no message.
	log.Reset()
	silent := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
	app.exec(t, `UPDATE submitter SET email = NULL, phone = NULL WHERE submission_id = $1`, silent.ID)
	for _, signer := range silent.Links {
		app.sign(t, signer.Slug, "complete")
	}
	if log.Len() != 0 {
		t.Errorf("log = %s, want nothing", log)
	}
}

// "Not configured" sends the person to the administrator, who would find nothing wrong.
func TestMailRequests_SettingsBroken(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	app.useMail(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.newMailedDocument(t, models.SigningModeParallel)
	org := app.organization(t, models.OrganizationRoleMember)
	requests := []struct {
		sender     auth
		path, body string
	}{
		{auth{}, "/v1/auth/signup", `{"email":"new@example.com","password":"SecureP@ss1","first_name":"A","last_name":"B"}`},
		{auth{}, forgotPath, forgotBody(testutil.User1.Email)},
		{as(t, testutil.User1, org), invitePath, inviteBody("a@example.com", "member")},
		{admin, "/v1/submissions/send", sendBody(doc)},
		{admin, "/v1/submitters/resend", resendBody(doc.Links[0])},
		{admin, "/v1/submissions/bulk", `{"template_id":"` + fixtureTemplate + `","submitters":[{"name":"A","email":"a@example.com"}]}`},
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
	admin := as(t, testutil.AdminUser, "")
	doc := app.newMailedDocument(t, models.SigningModeSequential)
	app.assert(t, admin, http.MethodPost, "/v1/submissions/send", sendBody(doc), http.StatusOK, "")
	mail.One(t, "0@example.com")
	update := func(email string) {
		t.Helper()
		app.exec(t, `UPDATE submitter SET name = NULL WHERE id = $1`, doc.Links[0].ID)
		app.assert(t, auth{}, http.MethodPost, "/v1/public/sign/"+doc.Links[0].Slug+"/update", `{"name":"Ann","email":"`+email+`"}`, http.StatusOK, "")
	}

	update("0@example.com")
	app.assertRecipients(t, "the same address", mail.Run(t))
	update("right@example.com")
	mail.One(t, "right@example.com")
	if jobs := app.data(t, "")["job"]; strings.Contains(jobs, "@") {
		t.Errorf("jobs = %s, want no address", jobs)
	}
}
