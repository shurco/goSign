package server

import (
	"net/http"
	"sync"
	"testing"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

// Nobody can sign a closed document, so the answer must not be "sent".
func TestClosedDocument_Refused(t *testing.T) {
	for name, statement := range map[string]string{
		"expired":   `UPDATE submission SET archived_at = now(), preferences = preferences || '{"state":"expired"}' WHERE id = $1`,
		"cancelled": `UPDATE submission SET archived_at = now() WHERE id = $1`,
		// Older versions wrote this state over the one of an expired document.
		"archived and sent": `UPDATE submission SET archived_at = now(), preferences = preferences || '{"state":"in_progress"}' WHERE id = $1`,
		"completed":         `UPDATE submitter SET status = 'completed' WHERE submission_id = $1`,
		"declined":          `UPDATE submitter SET status = 'declined' WHERE submission_id = $1 AND email = '2@example.com'`,
	} {
		t.Run(name, func(t *testing.T) {
			app := newAccessApp(t)
			app.useMail(t)
			admin := as(t, testutil.AdminUser, "")
			doc := app.newMailedDocument(t, models.SigningModeParallel)
			app.exec(t, statement, doc.ID)

			before := app.data(t, "")
			app.assert(t, admin, http.MethodPost, "/v1/submissions/send", sendBody(doc), http.StatusConflict, "document_closed")
			app.assert(t, admin, http.MethodPost, "/v1/submitters/resend", resendBody(doc.Links[0]), http.StatusConflict, "document_closed")
			app.assertUnchanged(t, name, "", before)
		})
	}
}

// The document expires while send runs: send must not write its state over the new one.
func TestClosedDocument_ExpiresMeanwhile(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.newMailedDocument(t, models.SigningModeParallel)
	release := app.holdUntilWaiting(t, `UPDATE submission SET archived_at = now(), preferences = preferences || '{"state":"expired"}' WHERE id = $1`, doc.ID)

	var wg sync.WaitGroup
	wg.Go(func() {
		app.assert(t, admin, http.MethodPost, "/v1/submissions/send", sendBody(doc), http.StatusConflict, "document_closed")
	})
	release(1)
	wg.Wait()
	var state string
	if err := app.pool.QueryRow(t.Context(), `SELECT preferences->>'state' FROM submission WHERE id = $1`, doc.ID).Scan(&state); err != nil || state != "expired" {
		t.Errorf("state = %q, %v, want expired", state, err)
	}
}

// Who has signed gets no invitation while the others still can.
func TestSend_SkipsWhoHasSigned(t *testing.T) {
	app := newAccessApp(t)
	mail := app.useMail(t)
	admin := as(t, testutil.AdminUser, "")
	for mode, want := range map[models.SigningMode][]string{
		models.SigningModeParallel:   {"1@example.com", "2@example.com"},
		models.SigningModeSequential: {"1@example.com"},
	} {
		doc := app.newMailedDocument(t, mode)
		app.exec(t, `UPDATE submitter SET status = 'completed' WHERE id = $1`, doc.Links[0].ID)
		app.assert(t, admin, http.MethodPost, "/v1/submitters/resend", resendBody(doc.Links[0]), http.StatusConflict, "document_closed")
		app.assert(t, admin, http.MethodPost, "/v1/submissions/send", sendBody(doc), http.StatusOK, "")
		if jobs := app.jobs(t); len(jobs) != len(want) {
			t.Errorf("%s: jobs = %+v, want one for each invited signer", mode, jobs)
		}
		app.assertRecipients(t, string(mode), mail.Run(t), want...)
		app.exec(t, `DELETE FROM job`)
	}
}
