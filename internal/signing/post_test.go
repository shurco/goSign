package signing

import (
	"slices"
	"strings"
	"time"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/testutil"
)

// The subjects of the English emails, after the address in post.want.
const (
	invited  = " You have been invited to sign a document"
	reminded = " Reminder: Document awaiting your signature"
	finished = " Document signed successfully"
	refused  = " A signer has declined your document"
)

// post is the mail server of a desk.
type post struct {
	d      *desk
	server *testutil.SMTPServer
	read   int
}

type email struct {
	To string
	testutil.Letter
}

// usePost starts a mail server and lets the desk use it.
func (d *desk) usePost() *post {
	d.t.Helper()

	server := testutil.StartSMTP(d.t, &testutil.SMTPServer{TLS: "none"})
	d.useMail(server.Port)
	onJob(jobs.KindSigningNotify, d.service.Notify)
	return &post{d: d, server: server}
}

// run runs the jobs that are due after the delay and returns the emails since the last time. The
// queue has the clock of the machine, and not the one of the desk.
func (p *post) run(delay time.Duration) []email {
	p.d.t.Helper()

	jobs.RunDue(p.d.t.Context(), p.d.pool, time.Now().Add(delay))
	all := p.server.Mails()
	var emails []email
	for _, mail := range all[p.read:] {
		emails = append(emails, email{mail.To, mail.Read(p.d.t)})
	}
	p.read = len(all)
	return emails
}

// want is run for the addresses and subjects of the emails, in any order.
func (p *post) want(delay time.Duration, want ...string) {
	p.d.t.Helper()

	var got []string
	for _, email := range p.run(delay) {
		got = append(got, email.To+" "+email.Subject)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		p.d.t.Errorf("emails = %q, want %q", got, want)
	}
}

// one is run for a test that expects one email.
func (p *post) one(want string) email {
	p.d.t.Helper()

	emails := p.run(0)
	if len(emails) != 1 || emails[0].To+" "+emails[0].Subject != want {
		p.d.t.Fatalf("emails = %+v, want %q", emails, want)
	}
	return emails[0]
}

func (d *desk) wantText(email email, want ...string) {
	d.t.Helper()

	for _, text := range want {
		if !strings.Contains(email.Text, text) {
			d.t.Errorf("email = %s\nwant %q in it", email.Text, text)
		}
	}
}

// wantWebhooks checks the events that go to the webhooks, as type:number.
func (d *desk) wantWebhooks(docID, want string) {
	d.t.Helper()

	got := d.text(`
		SELECT coalesce(string_agg((payload->>'type') || ':' || split_part(payload->>'event_id', ':', 2), ' '
			ORDER BY split_part(payload->>'event_id', ':', 2)::int), '')
		FROM job WHERE kind = $1 AND split_part(payload->>'event_id', ':', 1) = $2
	`, jobs.KindWebhookEvent, docID)
	if got != want {
		d.t.Errorf("webhooks = %q, want %q", got, want)
	}
}

// notified is how many emails the journal of the document has.
func (d *desk) notified(docID string) int {
	d.t.Helper()

	return strings.Count(d.events(docID), EventSignerNotified)
}
