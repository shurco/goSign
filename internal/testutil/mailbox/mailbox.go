// Package mailbox lets a test receive the emails that the app puts into the queue. It runs the
// jobs of the worker at once, in the test, and has a mail server for them.
package mailbox

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/export"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/sealing"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/worker/handlers"
	"github.com/shurco/firmisto/pkg/appdir"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// AppURL is where the links in the emails lead.
const AppURL = "https://app.example.com"

// Mailbox is the mail server in the settings of a database.
type Mailbox struct {
	*testutil.SMTPServer
	pool *pgxpool.Pool
	read int
}

// Mail is an email as the recipient sees it.
type Mail struct {
	To string
	testutil.Letter
}

// Use starts a mail server and saves it in the settings. A nil server is one that takes everything.
func Use(t *testing.T, pool *pgxpool.Pool, server *testutil.SMTPServer) *Mailbox {
	t.Helper()

	if server == nil {
		server = &testutil.SMTPServer{}
	}
	server.TLS = "none"
	m := &Mailbox{SMTPServer: testutil.StartSMTP(t, server), pool: pool}
	m.Up(t)

	if previous := config.Data().AppURL; previous != AppURL {
		config.Data().AppURL = AppURL
		t.Cleanup(func() { config.Data().AppURL = previous })
	}
	Register(t, pool)
	return m
}

// Register tells the queue who runs the jobs, as the worker does at its start.
func Register(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	settings, appURL := queries.NewSettingQueries(pool), config.Data().AppURL
	store, documents := files.New(pool, settings, appdir.LcFiles(), time.Now), signing.New(pool, signing.Options{AppURL: appURL})
	handlers.Register(handlers.Deps{
		Sealer:   sealing.New(pool, store, testpdf.Engine(t), sealing.NewKeys(pool, nil), documents, settings, appURL),
		Exporter: export.New(pool, store, documents),
		Files:    store,
	})
}

func (m *Mailbox) save(t *testing.T, port int) {
	t.Helper()

	_, err := queries.NewSettingQueries(m.pool).PatchGlobalSetting(t.Context(), "smtp", map[string]any{
		"provider": "smtp", "smtp_host": "127.0.0.1", "smtp_port": strconv.Itoa(port),
		"smtp_tls": "none", "smtp_auth": "none", "from_email": "from@example.com",
	}, "email")
	if err != nil {
		t.Fatalf("save the mail server: %v", err)
	}
}

// Up makes the mail server work again after Down.
func (m *Mailbox) Up(t *testing.T) { t.Helper(); m.save(t, m.Port) }

// Down makes the mail server refuse every connection.
func (m *Mailbox) Down(t *testing.T) { t.Helper(); m.save(t, 1) }

// Run runs the jobs that are due now and returns the emails that have come since the last time.
func (m *Mailbox) Run(t *testing.T) []Mail { t.Helper(); return m.RunIn(t, 0) }

// RunIn is Run at a later time, for example when a failed job runs again.
func (m *Mailbox) RunIn(t *testing.T, delay time.Duration) []Mail {
	t.Helper()

	jobs.RunDue(t.Context(), m.pool, time.Now().Add(delay))
	all := m.Mails()
	var mails []Mail
	for _, mail := range all[m.read:] {
		mails = append(mails, Mail{mail.To, mail.Read(t)})
	}
	m.read = len(all)
	return mails
}

// One is Run for a test that expects one email. It must be for the address.
func (m *Mailbox) One(t *testing.T, to string) Mail {
	t.Helper()

	mails := m.Run(t)
	if len(mails) != 1 || mails[0].To != to {
		t.Fatalf("emails = %+v, want one to %q", mails, to)
	}
	return mails[0]
}

// Link returns the rest of the only link in the text that begins with AppURL and the path.
func (m Mail) Link(t *testing.T, path string) string {
	t.Helper()

	var found []string
	for line := range strings.SplitSeq(m.Text, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), AppURL+path); ok {
			found = append(found, rest)
		}
	}
	if len(found) != 1 || found[0] == "" || !strings.Contains(m.HTML, AppURL+path+found[0]) {
		t.Fatalf("%q: links with %s = %q, want one, in the text and in the page: %s", m.Subject, path, found, m.Text)
	}
	return found[0]
}
