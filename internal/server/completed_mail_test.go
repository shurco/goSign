package server

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// twilio takes the place of the internet for the SMS.
type twilio struct {
	mu     sync.Mutex
	texts  []url.Values
	answer string // of a refusal
}

func (s *twilio) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	values, _ := url.ParseQuery(string(body))
	s.texts = append(s.texts, values)
	response := &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(s.answer)), Request: r}
	if s.answer != "" {
		response.StatusCode = http.StatusBadRequest
	}
	return response, nil
}

func (a accessApp) useSMS(t *testing.T) *twilio {
	t.Helper()

	stub, previous := &twilio{}, http.DefaultTransport
	http.DefaultTransport = stub
	t.Cleanup(func() { http.DefaultTransport = previous })
	a.saveSMS(t)
	return stub
}

func (a accessApp) saveSMS(t *testing.T) {
	t.Helper()
	a.assert(t, as(t, testutil.AdminUser, ""), http.MethodPut, "/v1/server/settings/sms",
		`{"twilio_enabled":true,"twilio_account_sid":"AC1","twilio_auth_token":"hidden","twilio_from_number":"+15550000"}`, http.StatusOK, "")
}

// The last signature brings the finished document to everybody, once, also if two sign at the same
// moment, and also after the organization is gone: the signers have a right to it.
func TestComplete_MailsAndSMS(t *testing.T) {
	useFixtureFiles(t)
	app := newAccessApp(t)
	doc := app.newContacts(t)
	mail, sms := app.useMail(t), app.useSMS(t)

	if got := app.sign(t, doc.Links[0].Slug, "complete"); got.status != http.StatusOK {
		t.Fatalf("complete: %d %s", got.status, got.body)
	}
	if jobs := app.jobs(t); len(jobs) != 0 {
		t.Errorf("jobs after the first signature = %+v", jobs)
	}
	if won := atOnce(2, func(i int) int { return app.sign(t, doc.Links[i+1].Slug, "complete").status }); won != 2 {
		t.Fatalf("%d of 2 signatures", won)
	}
	app.exec(t, `UPDATE organization SET archived_at = now()`)
	app.runJobs(t) // makes the file, and then the messages can go
	if jobs := app.data(t, "")["job"]; strings.Contains(jobs, "/s/") || strings.Contains(jobs, doc.Links[0].Slug) || strings.Contains(jobs, "+1555") {
		t.Errorf("jobs = %s, want no link and no phone number", jobs)
	}

	mails := mail.Run(t)
	app.assertRecipients(t, "completed", mails, "0@example.com", "1@example.com", "2@example.com")
	for _, m := range mails {
		if slug := m.Link(t, "/s/"); m.Subject != "Document signed successfully" || slug != doc.Links[m.To[0]-'0'].Slug {
			t.Errorf("email to %s: %q with the link %s", m.To, m.Subject, slug)
		}
	}
	want := url.Values{"From": {"+15550000"}, "To": {"+15550101"}, "Body": {"Your document is completed. Download: " + testAppURL + "/s/" + doc.Links[0].Slug}}
	if len(sms.texts) != 1 || sms.texts[0].Encode() != want.Encode() {
		t.Errorf("SMS = %v, want one: %v", sms.texts, want)
	}
	if strings.Contains(app.documentData(t), "signer.notified") {
		t.Error("the journal has an invitation that nobody sent")
	}
}

// A signature and its jobs are one change.
func TestComplete_SameTransaction(t *testing.T) {
	useFixtureFiles(t)
	app := newAccessApp(t)
	doc := app.newContacts(t)
	mail := app.useMail(t)
	app.exec(t, `ALTER TABLE job ADD CONSTRAINT refuse CHECK (kind = '') NOT VALID`)
	before := app.documentData(t)
	if got := app.sign(t, doc.Links[0].Slug, "complete"); got.status != http.StatusInternalServerError {
		t.Errorf("complete without a job: %d %s, want 500", got.status, got.body)
	}
	if app.documentData(t) != before {
		t.Error("the signature is stored without its jobs")
	}

	app.exec(t, `ALTER TABLE job DROP CONSTRAINT refuse`)
	app.signAll(t, doc)
	app.runJobs(t)
	app.assertRecipients(t, "completed", mail.Run(t), "0@example.com", "1@example.com", "2@example.com")
}

func TestSMSJob_Refused(t *testing.T) {
	for _, tt := range []struct {
		name, answer string
		want         job
	}{
		{"wrong number", `{"code":21211,"message":"The 'To' number is not valid: secret"}`, job{"signing.notify", "dead", "sms: twilio answered 400 with the code 21211", 1}},
		{"wrong sender", `{"code":21212,"message":"The 'From' number is not valid: secret"}`, job{"signing.notify", "queued", "sms: twilio answered 400 with the code 21212", 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			useFixtureFiles(t)
			app := newAccessApp(t)
			log := testutil.CaptureLog(t)
			sms := app.useSMS(t)
			sms.answer = tt.answer
			app.signAll(t, app.newContacts(t))
			app.runJobs(t) // the file
			app.runJobs(t) // the SMS
			app.assertJob(t, tt.name, tt.want)
			if strings.Contains(log.String(), "secret") {
				t.Errorf("log = %s, want it without the words of Twilio", log)
			}

			// The test button tells the administrator all of it.
			got := app.send(t, as(t, testutil.AdminUser, ""), http.MethodPost, "/v1/server/settings/sms/test", `{"to_phone":"+15550102"}`)
			if got.status != http.StatusBadRequest || !strings.Contains(got.body, "number is not valid: secret") {
				t.Errorf("test: %d %s, want the words of Twilio", got.status, got.body)
			}
		})
	}
}
