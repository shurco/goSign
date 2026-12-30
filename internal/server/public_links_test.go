package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// appWithFiles is an app that has the files of the fixtures.
func appWithFiles(t *testing.T) accessApp {
	t.Helper()

	useFixtureFiles(t)
	return newAccessApp(t)
}

// assertQR looks for the QR code in the PDF of a document. It leads to the page that checks the
// document, and never to a signer: anybody can read the paper.
func assertQR(t *testing.T, name string, pdf answer, documentID string) {
	t.Helper()

	address := testAppURL + "/verify?document=" + documentID
	if pdf.status != http.StatusOK || !strings.HasPrefix(pdf.body, "%PDF") || !testpdf.HasQR(t, []byte(pdf.body), address) {
		t.Errorf("%s: %d %.10q, want a PDF with a QR code of %s", name, pdf.status, pdf.body, address)
	}
}

// A signer has no account: every link outside the web app must lead to the page of the signer.
func TestPublicLinks(t *testing.T) {
	app := appWithFiles(t)
	mail := app.useMail(t)
	doc := app.newDocument(t, app.asKey(t, testutil.AdminUser.OrganizationID), fixtureTemplate, 3) // the author would get an email too
	slug := doc.Links[0].Slug
	page := testAppURL + "/s/" + slug

	app.sign(t, slug, "update")
	if m := mail.One(t, "signer@example.com"); m.Subject != invitationSubject || m.Link(t, "/s/") != slug {
		t.Errorf("email of update: %q %q, want %s", m.Subject, m.Text, page)
	}
	app.signAll(t, doc)
	app.runJobs(t)
	if m := mail.One(t, "signer@example.com"); m.Link(t, "/s/") != slug {
		t.Errorf("email of the finished document: %q, want %s", m.Text, page)
	}
	assertQR(t, "signer", app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+slug+"/document", ""), doc.ID)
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
	template := app.newContract(t, admin, "ann")
	app.exec(t, `UPDATE template SET name = 'Lease' WHERE id = $1`, template)

	got := app.send(t, admin, http.MethodPost, "/v1/documents", `{"template_id":"`+template+`","send":true,"signers":[`+mailSigner("ann")+`]}`,
		"Host", "evil.test", "X-Forwarded-Host", "evil.test", "X-Forwarded-Proto", "http", "Origin", "http://evil.test")
	token := app.token(t, admin, paperFrom(t, got, http.StatusCreated), 0)
	server.Run(t)
	mails := server.Mails()
	if len(mails) != 1 {
		t.Fatalf("%d emails, want one", len(mails))
	}
	text := strings.ReplaceAll(mails[0].Data, "=\n", "") // the end of a line that was too long
	if want := "Lease of Acme for Signer ann: " + testAppURL + "/s/" + token + " !"; mails[0].To != "ann@example.com" || !strings.Contains(text, want) || strings.Contains(text, "evil.test") {
		t.Errorf("email to %s: %s, want %q", mails[0].To, text, want)
	}
}

// PostgreSQL reads an id also in upper case and without hyphens. The finished PDF is still one file.
func TestPublicLinks_OnePDF(t *testing.T) {
	app := appWithFiles(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.newDocument(t, admin, fixtureTemplate, 3)
	app.signAll(t, doc)
	app.runJobs(t)
	first := app.send(t, admin, http.MethodGet, "/v1/signing-links/"+doc.ID+"/document", "")
	app.exec(t, `UPDATE template SET name = 'Changed after signing'`)

	for _, id := range []string{strings.ReplaceAll(doc.ID, "-", ""), strings.ToUpper(doc.ID), "{" + doc.ID + "}"} {
		app.assert(t, admin, http.MethodGet, "/v1/signing-links/"+id, "", http.StatusOK, "")
		if got := app.send(t, admin, http.MethodGet, "/v1/signing-links/"+id+"/document", ""); got.status != http.StatusOK || got.body != first.body {
			t.Errorf("%s: %d, the same file = %t", id, got.status, got.body == first.body)
		}
	}
	app.assertFinishedFiles(t, 1)
	for _, path := range []string{"/v1/signing-links/abc", "/v1/signing-links/abc/document"} {
		app.assert(t, admin, http.MethodGet, path, "", http.StatusNotFound, "not_found")
	}
}
