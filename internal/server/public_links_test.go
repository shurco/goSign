package server

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/shurco/gosign/internal/assets"
	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/testutil"
)

// appWithFiles is an app that builds finished PDFs. appURL is GOSIGN_APP_URL.
func appWithFiles(t *testing.T, appURL string) accessApp {
	t.Helper()

	useFixturePages(t)
	previous := config.Data().AppURL
	config.Data().AppURL = appURL
	t.Cleanup(func() { config.Data().AppURL = previous })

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
func assertQR(t *testing.T, name string, pdf answer, base string, doc document) {
	t.Helper()

	hasQR := false
	for _, signer := range doc.Links {
		hasQR = hasQR || strings.Contains(pdf.body, qrPixels(t, base+"/s/"+signer.Slug))
	}
	if pdf.status != http.StatusOK || !strings.HasPrefix(pdf.body, "%PDF") || !hasQR {
		t.Errorf("%s: %d %.10q, want a PDF with a QR code of %s/s/<slug>", name, pdf.status, pdf.body, base)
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
func (m *mailbox) waitFor(t *testing.T, subject string) string {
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
	for name, tt := range map[string]struct{ appURL, base string }{
		"address of the web app": {testAppURL, testAppURL},
		"address of the request": {"", "http://example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			app := appWithFiles(t, tt.appURL)
			mail := app.useMailbox(t)
			doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
			slug := doc.Links[0].Slug
			page := tt.base + "/s/" + slug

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
				got := app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+slug+"/"+file, "")
				assertQR(t, file, got, tt.base, doc)
			}
		})
	}
}

// Versions before this one stored the protocol, "HTTP/1.1", instead of the scheme.
func TestPublicLinks_OldAddress(t *testing.T) {
	for _, stored := range []string{"HTTP/1.1://old.example.com", ""} {
		app := appWithFiles(t, testAppURL)
		admin := as(t, testutil.AdminUser, "")
		for _, file := range []struct {
			name   string
			sender auth
			path   func(doc document) string
		}{
			{"member", admin, func(doc document) string { return "/v1/signing-links/" + doc.ID + "/document" }},
			{"signer", auth{}, func(doc document) string { return "/v1/public/sign/" + doc.Links[0].Slug + "/document" }},
			{"certificate", auth{}, func(doc document) string { return "/v1/public/sign/" + doc.Links[0].Slug + "/certificate" }},
		} {
			doc := app.newDocument(t, admin, fixtureTemplate, 3)
			app.exec(t, `UPDATE submitter SET status = 'completed', completed_at = now() WHERE submission_id = $1`, doc.ID)
			app.exec(t, `UPDATE submission SET preferences = jsonb_build_object('public_base_url', $2::text) WHERE id = $1`, doc.ID, stored)
			got := app.send(t, file.sender, http.MethodGet, file.path(doc), "")
			assertQR(t, file.name+", stored "+stored, got, testAppURL, doc)
		}
	}
}
