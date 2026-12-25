package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/shurco/gosign/internal/assets"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/appdir"
)

// appWithFiles is an app that builds finished PDFs.
func appWithFiles(t *testing.T) accessApp {
	t.Helper()

	useFixturePages(t)
	d := testDeps(t)
	files, err := assets.EnsureOnDisk(t.TempDir())
	if err != nil {
		t.Fatalf("assets: %v", err)
	}
	d.assetsDir = files.Dir
	return accessApp{App: newApp(d), pool: d.pool, notifications: d.notifications}
}

// assertQR looks for a QR code with the page of a signer in a PDF. It is of any signer: they are
// created at the same time, so they have no order.
func assertQR(t *testing.T, name string, pdf answer, doc document) {
	t.Helper()

	hasQR := false
	for _, signer := range doc.Links {
		hasQR = hasQR || strings.Contains(pdf.body, qrPixels(t, testAppURL+"/s/"+signer.Slug))
	}
	if pdf.status != http.StatusOK || !strings.HasPrefix(pdf.body, "%PDF") || !hasQR {
		t.Errorf("%s: %d %.10q, want a PDF with a QR code of %s/s/<slug>", name, pdf.status, pdf.body, testAppURL)
	}
}

// qrPixels is the QR code of the address as a PDF stores it: compressed as in the PNG.
func qrPixels(t *testing.T, address string) string {
	t.Helper()

	picture, err := qrcode.Encode(address, qrcode.Medium, 256)
	if err != nil {
		t.Fatal(err)
	}
	var pixels []byte
	for chunks := picture[8:]; len(chunks) > 0; {
		size := binary.BigEndian.Uint32(chunks)
		if bytes.Equal(chunks[4:8], []byte("IDAT")) {
			pixels = append(pixels, chunks[8:8+size]...)
		}
		chunks = chunks[12+size:]
	}
	return string(pixels)
}

// waitFor returns the first email with the subject; some are sent after the answer.
// oldMailbox takes the emails that do not go through the queue yet.
type oldMailbox struct {
	mu   sync.Mutex
	sent []models.Notification
}

func (m *oldMailbox) Type() models.NotificationType { return models.NotificationTypeEmail }

func (m *oldMailbox) Send(_ context.Context, n *models.Notification) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, *n)
	return nil
}

func (m *oldMailbox) waitFor(t *testing.T, subject string) string {
	t.Helper()

	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		m.mu.Lock()
		for _, mail := range m.sent {
			if mail.Subject == subject {
				m.mu.Unlock()
				return mail.Body
			}
		}
		m.mu.Unlock()
	}
	t.Fatalf("no email %q", subject)
	return ""
}

// A signer has no account: every link outside the web app must lead to the page of the signer.
func TestPublicLinks(t *testing.T) {
	app := appWithFiles(t)
	mail := &oldMailbox{}
	app.notifications.RegisterProvider(mail)
	doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
	slug := doc.Links[0].Slug
	page := testAppURL + "/s/" + slug

	app.sign(t, slug, "update")
	if body := mail.waitFor(t, "Document signing invitation"); !strings.Contains(body, " "+page+"\n") {
		t.Errorf("email of update: %q, want %s", body, page)
	}
	for _, signer := range doc.Links {
		app.sign(t, signer.Slug, "complete")
	}
	if body := mail.waitFor(t, "Completed document"); !strings.Contains(body, " "+page+"\n") {
		t.Errorf("email of the finished document: %q, want %s", body, page)
	}
	for _, file := range []string{"document", "certificate"} {
		assertQR(t, file, app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+slug+"/"+file, ""), doc)
	}
}

// The link in an invitation has the address from GOSIGN_APP_URL, whatever a request says, and the
// email has the texts and the names of the organization that sends it.
func TestMailSend_HostHeaderIgnored(t *testing.T) {
	app := appWithFiles(t)
	server := app.useMail(t)
	admin := as(t, testutil.AdminUser, "")
	app.assert(t, admin, http.MethodPut, "/v1/settings/email/templates/invitation?locale=en",
		`{"content":"{{define \"content\"}}{{.DocumentName}} of {{.SenderName}} for {{.RecipientName}}: {{.SigningLink}} !{{end}}"}`, http.StatusOK, "")
	app.exec(t, `UPDATE organization SET name = 'Acme' WHERE id = $1`, testutil.AdminUser.OrganizationID)
	app.exec(t, `UPDATE template SET name = 'Lease' WHERE id = $1`, fixtureTemplate)
	doc := app.newDocument(t, admin, fixtureTemplate, 3)
	app.exec(t, `UPDATE submitter SET name = 'Ann', email = 'ann@example.com' WHERE id = $1`, doc.Links[1].ID)

	got := app.send(t, admin, http.MethodPost, "/v1/submitters/resend", `{"submitter_id":"`+doc.Links[1].ID+`"}`,
		"Host", "evil.test", "X-Forwarded-Host", "evil.test", "X-Forwarded-Proto", "http", "Origin", "http://evil.test")
	mails := server.Mails()
	if got.status != http.StatusOK || len(mails) != 1 {
		t.Fatalf("resend: %d %s, %d emails, want one", got.status, got.body, len(mails))
	}
	text := strings.ReplaceAll(mails[0].Data, "=\n", "") // the end of a line that was too long
	if want := "Lease of Acme for Ann: " + testAppURL + "/s/" + doc.Links[1].Slug + " !"; mails[0].To != "ann@example.com" || !strings.Contains(text, want) || strings.Contains(text, "evil.test") {
		t.Errorf("email to %s: %s, want %q", mails[0].To, text, want)
	}
}

// Older versions stored the address of a request with the document. Anybody could choose it.
func TestPublicLinks_StoredAddress(t *testing.T) {
	app := appWithFiles(t)
	admin := as(t, testutil.AdminUser, "")
	for name, file := range map[string]struct {
		sender auth
		path   func(doc document) string
	}{
		"member":      {admin, func(doc document) string { return "/v1/signing-links/" + doc.ID + "/document" }},
		"signer":      {auth{}, func(doc document) string { return "/v1/public/sign/" + doc.Links[0].Slug + "/document" }},
		"certificate": {auth{}, func(doc document) string { return "/v1/public/sign/" + doc.Links[0].Slug + "/certificate" }},
	} {
		doc := app.newDocument(t, admin, fixtureTemplate, 3)
		app.exec(t, `UPDATE submitter SET status = 'completed', completed_at = now() WHERE submission_id = $1`, doc.ID)
		app.exec(t, `UPDATE submission SET preferences = '{"public_base_url": "http://evil.test"}' WHERE id = $1`, doc.ID)
		assertQR(t, name, app.send(t, file.sender, http.MethodGet, file.path(doc), ""), doc)
	}
}

// PostgreSQL reads an id also in upper case and without hyphens. The finished PDF is still one file.
func TestPublicLinks_OnePDF(t *testing.T) {
	app := appWithFiles(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.newDocument(t, admin, fixtureTemplate, 3)
	app.exec(t, `UPDATE submitter SET status = 'completed', completed_at = now() WHERE submission_id = $1`, doc.ID)
	first := app.send(t, admin, http.MethodGet, "/v1/signing-links/"+doc.ID+"/document", "")
	app.exec(t, `UPDATE template SET name = 'Changed after signing'`)

	for _, id := range []string{strings.ReplaceAll(doc.ID, "-", ""), strings.ToUpper(doc.ID), "{" + doc.ID + "}"} {
		app.assert(t, admin, http.MethodGet, "/v1/signing-links/"+id, "", http.StatusOK, "")
		if got := app.send(t, admin, http.MethodGet, "/v1/signing-links/"+id+"/document", ""); got.status != http.StatusOK || got.body != first.body {
			t.Errorf("%s: %d, the same file = %t", id, got.status, got.body == first.body)
		}
	}
	if files, err := os.ReadDir(appdir.LcSigned()); err != nil || len(files) != 1 {
		t.Errorf("finished files = %v, %v, want one", files, err)
	}
	for _, path := range []string{"/v1/signing-links/abc", "/v1/signing-links/abc/document"} {
		app.assert(t, admin, http.MethodGet, path, "", http.StatusNotFound, "not_found")
	}
}
