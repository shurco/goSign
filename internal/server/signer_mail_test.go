package server

import (
	"net/http"
	"slices"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/internal/testutil/mailbox"
)

const invitationSubject = "You have been invited to sign a document"

func recipients(mails []mailbox.Mail) []string {
	to := []string{}
	for _, m := range mails {
		to = append(to, m.To)
	}
	slices.Sort(to)
	return to
}

func (a accessApp) assertRecipients(t *testing.T, step string, mails []mailbox.Mail, want ...string) {
	t.Helper()

	if got := recipients(mails); !slices.Equal(got, want) {
		t.Errorf("%s: emails to %q, want %q", step, got, want)
	}
}

// The same Message-ID in every attempt lets a mailbox recognize a repeated email.
func TestSignerMail_MessageID(t *testing.T) {
	app := newAccessApp(t)
	mail := app.useMail(t)
	user := as(t, testutil.User1, "")
	app.newPaper(t, user, app.newSignable(t, user), true, mailSigner("first"))

	first := mail.One(t, "first@example.com")
	app.exec(t, `UPDATE job SET status = 'running', locked_until = now() - interval '1 second', finished_at = NULL WHERE kind = 'signing.notify'`) // the worker stopped before it could save the result
	second := mail.One(t, "first@example.com")
	if first.ID != second.ID {
		t.Errorf("Message-ID = %s and %s, want the same", first.ID, second.ID)
	}
}

func TestSignerMail_Refused(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	template := app.newSignable(t, user)
	draft := app.newPaper(t, user, template, false, `{"role_id":"first","name":"Ann","delivery":"email"}`)
	sent := app.newPaper(t, user, template, true, linkSigner("first", "ann@example.com"))
	check := func(step string, sendStatus int, sendCode string, remindStatus int, remindCode string) {
		t.Helper()
		before := app.data(t, "")
		app.assert(t, user, http.MethodPost, "/v1/documents/"+draft.ID+"/send", "", sendStatus, sendCode)
		app.assert(t, user, http.MethodPost, "/v1/documents/"+sent.ID+"/remind", "", remindStatus, remindCode)
		app.assertUnchanged(t, step, "", before)
	}

	app.useMail(t)
	check("nobody gets an email", http.StatusUnprocessableEntity, "fields_invalid", http.StatusConflict, "signer_no_email")
	app.exec(t, `DELETE FROM setting WHERE key = 'smtp'`)
	app.assert(t, user, http.MethodPatch, "/v1/documents/"+draft.ID, `{"signers":[`+mailSigner("first")+`]}`, http.StatusOK, "")
	check("no mail server", http.StatusServiceUnavailable, "email_not_configured", http.StatusServiceUnavailable, "email_not_configured")
}
