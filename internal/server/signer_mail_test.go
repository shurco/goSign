package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/internal/testutil/mailbox"
)

const invitationSubject = "You have been invited to sign a document"

// newMailedDocument is a document of three signers with the addresses 0@example.com to 2@example.com.
func (a accessApp) newMailedDocument(t *testing.T, mode models.SigningMode) document {
	t.Helper()

	doc := a.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
	for i, signer := range doc.Links {
		a.exec(t, `UPDATE submitter SET name = 'Ann', email = $2, metadata = metadata || jsonb_build_object('order', $3::int) WHERE id = $1`, signer.ID, fmt.Sprintf("%d@example.com", i), i)
	}
	a.exec(t, `UPDATE submission SET preferences = preferences || jsonb_build_object('signing_mode', $2::text) WHERE id = $1`, doc.ID, mode)
	return doc
}

func sendBody(doc document) string { return fmt.Sprintf(`{"submission_id":%q}`, doc.ID) }
func resendBody(l link) string     { return fmt.Sprintf(`{"submitter_id":%q}`, l.ID) }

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

// The journal says "sent" when the mail server has the email, not when somebody pressed the button.
func TestSignerMail_SendAndResend(t *testing.T) {
	app := newAccessApp(t)
	mail := app.useMail(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.newMailedDocument(t, models.SigningModeParallel)
	sent := func() int {
		t.Helper()
		return len(slices.DeleteFunc(app.events(t), func(e string) bool { return !strings.HasPrefix(e, "submitter.sent submitter ") }))
	}

	mail.Down(t)
	for range 2 {
		app.assert(t, admin, http.MethodPost, "/v1/submissions/send", sendBody(doc), http.StatusOK, "")
	}
	app.assertRecipients(t, "mail server down", mail.Run(t))
	if got := sent(); got != 0 {
		t.Errorf("%d events before any email was sent", got)
	}
	if jobs := app.data(t, "")["job"]; strings.Contains(jobs, "/s/") || strings.Contains(jobs, doc.Links[0].Slug) || !strings.Contains(jobs, doc.Links[0].ID) {
		t.Errorf("jobs = %s, want the ids of the signers and no link", jobs)
	}

	mail.Up(t)
	mails := mail.RunIn(t, time.Minute)
	app.assertRecipients(t, "send", mails, "0@example.com", "1@example.com", "2@example.com")
	for _, m := range mails {
		slug := m.Link(t, "/s/")
		if m.Subject != invitationSubject || slug != doc.Links[m.To[0]-'0'].Slug || !strings.Contains(m.Text, "Hello Ann,") {
			t.Errorf("email to %s: %q, link %s: %s", m.To, m.Subject, slug, m.Text)
		}
	}
	if got := sent(); got != 3 {
		t.Errorf("%d events, want one for each email", got)
	}

	app.assert(t, admin, http.MethodPost, "/v1/submitters/resend", resendBody(doc.Links[1]), http.StatusOK, "")
	app.assertRecipients(t, "within a minute", mail.RunIn(t, time.Minute))
	app.exec(t, `UPDATE job SET created_at = created_at - interval '61 seconds'`)
	for range 2 {
		app.assert(t, admin, http.MethodPost, "/v1/submitters/resend", resendBody(doc.Links[1]), http.StatusOK, "")
	}
	app.assertRecipients(t, "resend", mail.Run(t), "1@example.com")

	sequential := app.newMailedDocument(t, models.SigningModeSequential)
	app.assert(t, admin, http.MethodPost, "/v1/submissions/send", sendBody(sequential), http.StatusOK, "")
	app.assertRecipients(t, "one after another", mail.Run(t), "0@example.com")
}

// The same Message-ID in every attempt lets a mailbox recognize a repeated email.
func TestSignerMail_MessageID(t *testing.T) {
	app := newAccessApp(t)
	mail := app.useMail(t)
	doc := app.newMailedDocument(t, models.SigningModeSequential)
	app.assert(t, as(t, testutil.AdminUser, ""), http.MethodPost, "/v1/submissions/send", sendBody(doc), http.StatusOK, "")

	first := mail.One(t, "0@example.com")
	app.exec(t, `UPDATE job SET status = 'running', locked_until = now() - interval '1 second', finished_at = NULL`) // the worker stopped before it could save the result
	second := mail.One(t, "0@example.com")
	if first.ID != second.ID {
		t.Errorf("Message-ID = %s and %s, want the same", first.ID, second.ID)
	}
}

func TestSignerMail_SkipsFinished(t *testing.T) {
	for name, change := range map[string]string{
		"signer completed":      `UPDATE submitter SET status = 'completed' WHERE id = $1`,
		"signer declined":       `UPDATE submitter SET status = 'declined' WHERE id = $1`,
		"another declined":      `UPDATE submitter SET status = 'declined' WHERE id <> $1`,
		"document expired":      `UPDATE submission SET archived_at = now() WHERE id = (SELECT submission_id FROM submitter WHERE id = $1)`,
		"signer removed":        `DELETE FROM submitter WHERE id = $1`,
		"organization archived": `UPDATE organization SET archived_at = now() WHERE $1::uuid IS NOT NULL`,
	} {
		t.Run(name, func(t *testing.T) {
			app := newAccessApp(t)
			mail := app.useMail(t)
			doc := app.newMailedDocument(t, models.SigningModeSequential)
			app.assert(t, as(t, testutil.AdminUser, ""), http.MethodPost, "/v1/submissions/send", sendBody(doc), http.StatusOK, "")
			app.exec(t, change, doc.Links[0].ID)
			events := app.events(t)

			app.assertRecipients(t, name, mail.Run(t))
			app.assertJob(t, name, job{"mail.send", "done", "", 1})
			if got := app.events(t); !slices.Equal(got, events) {
				t.Errorf("events = %q, want %q", got, events)
			}
		})
	}
}

func TestSignerMail_Refused(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.newMailedDocument(t, models.SigningModeSequential)
	requests := map[string]string{
		"/v1/submissions/send": sendBody(doc), "/v1/submitters/resend": resendBody(doc.Links[0]),
		"/v1/submissions/bulk": `{"template_id":"` + fixtureTemplate + `","signing_mode":"parallel","submitters":[{"name":"A"},{"name":"B","email":"b@example.com"}]}`,
	}
	before := app.data(t, "")
	for path, body := range requests {
		app.assert(t, admin, http.MethodPost, path, body, http.StatusServiceUnavailable, "email_not_configured")
	}
	app.assertUnchanged(t, "no mail server", "", before)

	app.useMail(t)
	app.exec(t, `UPDATE submitter SET email = NULL`)
	requests["/v1/submissions/bulk"] = strings.Replace(requests["/v1/submissions/bulk"], "b@example.com", "b", 1)
	before = app.data(t, "")
	for path, body := range requests {
		want := http.StatusConflict
		if path == "/v1/submissions/bulk" {
			want = http.StatusBadRequest
		}
		app.assert(t, admin, http.MethodPost, path, body, want, "validation_failed")
	}
	// The client learns which row to correct.
	got := app.send(t, admin, http.MethodPost, "/v1/submissions/bulk", `{"template_id":"`+fixtureTemplate+`","submitters":[{"name":"A"},{"name":"B","email":"b"},{"email":"c@example.com"}]}`)
	if got.status != http.StatusBadRequest || !strings.Contains(got.body, "Submitters[1].Email must be a valid email; Submitters[2].Name is required") {
		t.Errorf("bulk: %d %s, want the rows 1 and 2", got.status, got.body)
	}
	app.assertUnchanged(t, "no address", "", before)
}

// A document exists only together with its email, and the trouble of one person is not the trouble
// of the others.
func TestBulkCreate_OneFails(t *testing.T) {
	app := newAccessApp(t)
	mail := app.useMail(t)
	app.exec(t, `ALTER TABLE submitter ADD CONSTRAINT refuse CHECK (name <> 'No signer')`)
	app.exec(t, `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF EXISTS (SELECT 1 FROM submitter WHERE name = 'No job' AND id::text = NEW.payload->>'signer_id') THEN RAISE 'refused'; END IF;
		RETURN NEW; END $$`)
	app.exec(t, `CREATE TRIGGER refuse BEFORE INSERT ON job FOR EACH ROW EXECUTE FUNCTION refuse()`)

	got := app.send(t, as(t, testutil.AdminUser, ""), http.MethodPost, "/v1/submissions/bulk", `{"template_id":"`+fixtureTemplate+`","signing_mode":"parallel","submitters":[
		{"name":"A","email":"a@example.com"},{"name":"No signer","email":"b@example.com"},{"name":"No job","email":"c@example.com"},{"name":"By hand"},{"name":"D","email":"d@example.com"}]}`)
	var answer struct {
		Created int      `json:"total_created"`
		IDs     []string `json:"submission_ids"`
		Failed  []int    `json:"failed_rows"`
	}
	if err := json.Unmarshal(got.Data, &answer); err != nil || got.status != http.StatusOK || answer.Created != 3 || !slices.Equal(answer.Failed, []int{1, 2}) {
		t.Fatalf("bulk: %d %s, want 3 documents and the failed rows 1 and 2", got.status, got.body)
	}
	app.assertRecipients(t, "bulk", mail.Run(t), "a@example.com", "d@example.com")

	var documents, signers, sent int
	if err := app.pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM submission WHERE id = ANY($1::uuid[])), (SELECT count(*) FROM submitter),
		       (SELECT count(*) FROM submission WHERE preferences->>'state' = 'in_progress')
	`, answer.IDs).Scan(&documents, &signers, &sent); err != nil || documents != 3 || signers != 3 || sent != 2 {
		t.Errorf("%d documents of the answer, %d signers, %d sent, %v, want 3, 3 and 2", documents, signers, sent, err)
	}
	if created := app.data(t, "")["submission"]; strings.Count(created, "\n") != 2 {
		t.Errorf("documents = %s, want three", created)
	}
}
