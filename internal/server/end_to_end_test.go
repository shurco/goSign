package server

import (
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
)

// pdfText is what a person can read in a PDF.
func pdfText(t *testing.T, content string) string {
	t.Helper()

	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil && os.Getenv("CI") != "true" {
		t.Skip("pdftotext not found")
	}
	cmd := exec.CommandContext(t.Context(), pdftotext, "-", "-")
	cmd.Stdin = strings.NewReader(content)
	text, err := cmd.Output()
	if err != nil {
		t.Fatalf("pdftotext: %v", err)
	}
	return string(text)
}

// A new user signs up and sends a contract. Two people sign it one after another, with the links from
// their emails, and everybody gets the finished file.
func TestEndToEnd(t *testing.T) {
	testutil.UseRedis(t)
	app := appWithFiles(t)
	mail := app.useMail(t)

	assertAnswer(t, "sign up", app.signUp(t, "sender@example.com", ""), http.StatusOK, "")
	token := mail.One(t, "sender@example.com").Link(t, verifyLink)
	app.assert(t, auth{}, http.MethodPost, verifyPath, tokenBody(token), http.StatusOK, "")
	sender := app.signIn(t, "sender@example.com", "SecureP@ss1").auth()

	doc := app.newPaper(t, sender, app.newContract(t, sender, "ann", "bob"), true, mailSigner("ann"), mailSigner("bob"))
	links := map[string]string{}
	for _, role := range []string{"ann", "bob"} { // the email of bob comes after the signature of ann
		invitation := mail.One(t, role+"@example.com")
		if invitation.Subject != invitationSubject {
			t.Errorf("%s: subject = %q", role, invitation.Subject)
		}
		links[role] = invitation.Link(t, "/s/")
		app.assertSigner(t, role+" opens", links[role], http.MethodPost, "/open", "", http.StatusOK, "")
		assertAnswer(t, role+" signs", app.signAnswer(t, links[role], role, "Answer of "+role), http.StatusOK, "")
	}
	app.assertRecipients(t, "completed", mail.Run(t), "ann@example.com", "bob@example.com", "sender@example.com")

	if got := app.paper(t, sender, doc.ID); got.Status != "completed" || got.Signers[0].State != "signed" || got.Signers[1].State != "signed" {
		t.Errorf("document = %+v, want it completed", got)
	}
	file := app.send(t, sender, http.MethodGet, "/v1/documents/"+doc.ID+"/file", "")
	assertQR(t, "sender", file, doc.ID)
	if text := pdfText(t, file.body); !strings.Contains(text, "Answer of ann") || !strings.Contains(text, "Answer of bob") {
		t.Errorf("text of the file = %q, want both answers", text)
	}
	for role, link := range links {
		if got := app.signer(t, link, http.MethodGet, "/file", ""); got.status != http.StatusOK || got.body != file.body {
			t.Errorf("%s: file: %d, the same as of the sender = %t", role, got.status, got.body == file.body)
		}
	}
}
