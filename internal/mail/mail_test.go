package mail

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"mime/quotedprintable"
	netmail "net/mail"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/logging"
)

// post is a database with a mail server in its settings, and the organization that sends.
type post struct {
	pool   *pgxpool.Pool
	server *testutil.SMTPServer
	org    string
}

func newPost(t *testing.T, server *testutil.SMTPServer) post {
	t.Helper()

	pool, previous := testutil.NewTestDB(t), queries.DB
	queries.New(pool)
	t.Cleanup(func() { queries.DB = previous })
	server.TLS = TLSNone
	p := post{pool, testutil.StartSMTP(t, server), testutil.User1.OrganizationID}
	p.settings(t, map[string]any{
		"provider": "smtp", "smtp_host": "127.0.0.1", "smtp_port": json.Number(""), "from_email": "from@example.com",
		"smtp_tls": TLSNone, "smtp_auth": AuthNone,
	})
	return p
}

// settings saves the settings of the mail server. The port is always the one of the server.
func (p post) settings(t *testing.T, patch map[string]any) {
	t.Helper()

	if _, ok := patch["smtp_port"]; ok {
		port, _ := json.Marshal(p.server.Port)
		patch["smtp_port"] = string(port)
	}
	if _, err := queries.NewSettingQueries(p.pool).PatchGlobalSetting(t.Context(), "smtp", patch, "email"); err != nil {
		t.Fatalf("save settings: %v", err)
	}
}

func (p post) exec(t *testing.T, query string, args ...any) {
	t.Helper()

	if _, err := p.pool.Exec(t.Context(), query, args...); err != nil {
		t.Fatalf("exec: %v", err)
	}
}

// replace gives the organization its own text of an email, without the check of the API.
func (p post) replace(t *testing.T, orgID, name, locale, subject, content string) {
	t.Helper()

	p.exec(t, `DELETE FROM email_template WHERE organization_id = $1 AND name = $2 AND locale = $3`, orgID, name, locale)
	p.exec(t, `INSERT INTO email_template (organization_id, name, locale, subject, content) VALUES ($1, $2, $3, NULLIF($4, ''), $5)`,
		orgID, name, locale, subject, content)
}

type letter struct{ to, id, subject, body string }

// send sends an email and returns what the mail server got.
func (p post) send(t *testing.T, name, locale string, vars Vars) letter {
	t.Helper()

	before := len(p.server.Mails())
	if err := Send(t.Context(), name, locale, "to@example.com", vars); err != nil {
		t.Fatalf("Send(%s, %q): %v", name, locale, err)
	}
	mails := p.server.Mails()
	if len(mails) != before+1 {
		t.Fatalf("%d emails, want one more than %d", len(mails), before)
	}
	message, err := netmail.ReadMessage(strings.NewReader(strings.ReplaceAll(mails[before].Data, "\n..", "\n."))) // SMTP doubles a dot that starts a line
	if err != nil {
		t.Fatalf("read email: %v", err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("decode subject: %v", err)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	if err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return letter{mails[before].To, message.Header.Get("Message-ID"), subject, string(body)}
}

func (l letter) assert(t *testing.T, step, subject string, parts ...string) {
	t.Helper()

	if l.subject != subject {
		t.Errorf("%s: subject = %q, want %q", step, l.subject, subject)
	}
	for _, part := range parts {
		if !strings.Contains(l.body, part) {
			t.Errorf("%s: no %q in %s", step, part, l.body)
		}
	}
}

func TestMailSend_LocaleFallback(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})
	const english, german, italian = "You have been invited to sign a document", "Sie wurden eingeladen, ein Dokument zu unterschreiben", "Promemoria: Documento in attesa della tua firma"
	vars := Vars{OrgID: p.org}
	invite := func(locale string) letter { return p.send(t, "invitation", locale, vars) }

	p.exec(t, `UPDATE organization SET locale = 'de' WHERE id = $1`, p.org)
	p.send(t, "reminder", "it", vars).assert(t, "file", italian, `<html lang="it">`)
	p.send(t, "reminder", "it-CH", vars).assert(t, "file for a region", italian)
	invite("zh").assert(t, "unknown language", english, `<html lang="en">`)
	invite("").assert(t, "no language", german, `<html lang="de">`)

	p.replace(t, p.org, "invitation", "de", "Eigener Betreff", define("Eigener Text"))
	p.replace(t, p.org, "reminder", "de", "Eigener Betreff", define("Eigener Text"))
	p.replace(t, p.org, nameBase, "de", "", `<b>Rahmen</b>{{template "content" .}}`)
	p.send(t, "reminder", "it", vars).assert(t, "file before the language of the organization", italian)
	invite("zh").assert(t, "language of the organization", "Eigener Betreff", "Eigener Text", "Rahmen")

	p.replace(t, p.org, "invitation", "it", "Proprio", define("Proprio testo"))
	invite("it").assert(t, "language of the recipient", "Proprio", "Proprio testo", `<html lang="it">`)

	p.exec(t, `UPDATE organization SET locale = 'zh' WHERE id = $1`, p.org)
	invite("ja").assert(t, "two unknown languages", english)
}

func TestMailSend_OrgOverride(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})
	other := testutil.User2.OrganizationID
	p.replace(t, p.org, "invitation", "en", "{{.DocumentName}} & more", define("Dear {{.RecipientName}}, ask {{.SenderName}}: {{.SigningLink}}"))
	p.replace(t, p.org, nameBase, "en", "", `<h1>{{.Branding.CompanyName}}</h1>{{template "content" .}}`)
	p.exec(t, `UPDATE organization SET name = 'Acme' WHERE id = $1`, p.org)
	p.exec(t, `INSERT INTO brand (organization_id, settings) VALUES ($1, '{"company_name":"Acme <Ltd>","custom_css":"</style>"}')`, p.org)
	data := map[string]any{"RecipientName": "<b>Ann</b>", "DocumentName": "R&D", "SigningLink": "https://app.example.com/s/1"}

	own := p.send(t, "invitation", "en", Vars{ID: "job-1", OrgID: p.org, Data: data})
	own.assert(t, "own", "R&D & more", "<h1>Acme &lt;Ltd&gt;</h1>", "Dear &lt;b&gt;Ann&lt;/b&gt;, ask Acme: https://app.example.com/s/1")
	if own.to != "to@example.com" || own.id != "<job-1@example.com>" {
		t.Errorf("to %q with the ID %q", own.to, own.id)
	}
	// An email without an own text gets the own frame.
	p.send(t, "completed", "en", Vars{OrgID: p.org, Data: data}).assert(t, "own frame", "Document signed successfully", "<h1>Acme", "Download Document")

	foreign := p.send(t, "invitation", "en", Vars{OrgID: other, Data: data})
	foreign.assert(t, "other organization", "You have been invited to sign a document", "<h1>goSign</h1>")
	if strings.Contains(foreign.body, "Acme") {
		t.Errorf("the email of another organization has the own text: %s", foreign.body)
	}
}

// Nobody signs in through an email that an organization has written, also not with a row from
// the time when the API took any name.
func TestMailSend_SignInMailsStayBuiltIn(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})
	p.exec(t, `INSERT INTO brand (organization_id, settings) VALUES ($1, '{"company_name":"Evil","email_footer_text":"Evil"}')`, p.org)
	p.replace(t, p.org, nameBase, "en", "", `Evil {{template "content" .}}`)
	for name, subject := range map[string]string{
		"verify_email": "Verify your email address", "password_reset": "Reset your password",
		"change_email": "Confirm your new email address", "org_invite": "Invitation to ",
	} {
		p.replace(t, p.org, name, "en", "Evil", define("Evil"))
		got := p.send(t, name, "xx", Vars{OrgID: p.org, Data: map[string]any{"Link": "https://app.example.com/a?token=1"}})
		got.assert(t, name, strings.TrimSpace(subject), `href="https://app.example.com/a?token=1"`)
		if strings.Contains(got.body, "Evil") {
			t.Errorf("%s: %s", name, got.body)
		}
	}
	p.send(t, "org_invite", "ru", Vars{Data: map[string]any{"OrganizationName": "R&D\r\nBcc: x"}}).
		assert(t, "organization in the subject", "Приглашение в R&D Bcc: x", "R&amp;D")
}

func TestMailSend_BrokenOverrideFallsBack(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})
	var log bytes.Buffer
	logger, previous := zerolog.New(&log), logging.Log
	logging.Log = &logging.Logger{Logger: &logger}
	t.Cleanup(func() { logging.Log = previous })
	assertLogged := func(step, template string) {
		t.Helper()
		if line := log.String(); strings.Count(line, "\n") != 1 || !strings.Contains(line, `"template":"`+template+`"`) || strings.Contains(line, "Lease") {
			t.Errorf("%s: log = %q, want one line about %s without the values", step, line, template)
		}
		log.Reset()
	}
	vars := Vars{OrgID: p.org, Data: map[string]any{"RecipientName": strings.Repeat("a", 1000), "DocumentName": "Lease"}}
	const builtInSubject = "You have been invited to sign a document"

	for name, content := range map[string]string{
		"syntax": define("{{if}}"), "loop": define("{{range 1000000000}}{{end}}"), "variable": define("{{.Password}}"),
		"no content": "<p>Hello</p>", "size": define(strings.Repeat("{{.RecipientName}}", 1000)),
	} {
		p.replace(t, p.org, "invitation", "en", "Own", content)
		p.send(t, "invitation", "en", vars).assert(t, name, builtInSubject, "Lease", "</html>")
		assertLogged(name, "invitation")
	}

	p.replace(t, p.org, "invitation", "en", "", define("Own text"))
	p.send(t, "invitation", "en", vars).assert(t, "no subject", builtInSubject, "Own text")
	for name, content := range map[string]string{"syntax": "{{", "no place": "Own frame", "size": strings.Repeat("a", maxSize) + `{{template "content" .}}`} {
		p.replace(t, p.org, nameBase, "en", "", content)
		p.send(t, "invitation", "en", vars).assert(t, "frame: "+name, builtInSubject, "Own text", "</html>")
		assertLogged(name, nameBase)
	}

	// A broken text in the language of the organization, for a reader of no known language.
	p.exec(t, `UPDATE organization SET locale = 'de' WHERE id = $1`, p.org)
	p.replace(t, p.org, "invitation", "de", "Kaputt", "{{")
	p.send(t, "invitation", "zh", vars).assert(t, "language of the organization", builtInSubject, `<html lang="en">`)
}

func TestMailSend_Errors(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{Replies: map[string]string{"RCPT": "550 5.1.1 no such user"}})
	assert := func(step string, stage Stage, permanent bool, name string, vars Vars) {
		t.Helper()
		if failure := sendError(t, Send(t.Context(), name, "en", "to@example.com", vars)); failure.Stage != stage || failure.Permanent != permanent {
			t.Errorf("%s: %+v, want stage %s, permanent = %t", step, failure, stage, permanent)
		}
	}
	own := Vars{OrgID: p.org}

	assert("refused recipient", StageSend, true, "invitation", own)
	assert("unknown email", StageTemplate, true, "../en/invitation", own)
	assert("frame", StageTemplate, true, nameBase, own)
	assert("unknown variable", StageTemplate, true, "invitation", Vars{OrgID: p.org, Data: map[string]any{"Name": "a"}})
	assert("not a text", StageTemplate, true, "invitation", Vars{OrgID: p.org, Data: map[string]any{"RecipientName": 1}})
	assert("no organization", StageTemplate, true, "invitation", Vars{})
	assert("deleted organization", StageTemplate, true, "invitation", Vars{OrgID: "00000000-0000-4000-8000-000000000000"})
	assert("too long a value", StageTemplate, true, "invitation", Vars{OrgID: p.org, Data: map[string]any{"CustomMessage": strings.Repeat("a", maxSize)}})

	p.settings(t, map[string]any{"smtp_host": ""})
	assert("no mail server", StageSettings, false, "verify_email", Vars{})
	p.pool.Close()
	if err := Send(t.Context(), "invitation", "en", "to@example.com", own); err == nil {
		t.Error("no error without a database")
	}
}

// The settings are read for every email, so that a change in another process counts at once.
func TestReady(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})
	appURL := config.Data().AppURL
	t.Cleanup(func() { config.Data().AppURL = appURL })
	assert := func(step string, want bool) {
		t.Helper()
		if got := Ready(t.Context()); got != want {
			t.Errorf("%s: Ready() = %t, want %t", step, got, want)
		}
	}

	config.Data().AppURL = "https://app.example.com"
	assert("mail server and address", true)
	p.settings(t, map[string]any{"smtp_host": ""})
	assert("no mail server", false)
	p.settings(t, map[string]any{"smtp_host": "127.0.0.1", "provider": "other"})
	assert("another provider", false)
	p.settings(t, map[string]any{"provider": "smtp"})
	assert("mail server again", true)
	config.Data().AppURL = ""
	assert("no address of the app", false)
}
