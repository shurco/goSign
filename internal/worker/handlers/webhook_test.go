package handlers_test

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
)

// The email about a switched off webhook reads the state at the time of the job.
func TestWebhookDisabledEmail(t *testing.T) {
	pool, previous := testutil.NewTestDB(t), queries.DB
	queries.New(pool)
	t.Cleanup(func() { queries.DB = previous })
	box := mailbox.Use(t, pool, nil)

	org, owner, other := testutil.User1.OrganizationID, testutil.User1, testutil.User2
	hooks := queries.NewWebhookQueries(pool)
	webhook := func(enabled bool) string {
		t.Helper()
		hook := &models.Webhook{URL: "https://receiver.example.com/hook", Events: []string{"*"}, Enabled: enabled}
		if err := hooks.CreateWebhook(t.Context(), org, hook); err != nil {
			t.Fatal(err)
		}
		return hook.ID
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	mails := func(webhookID, userID string) []mailbox.Mail {
		t.Helper()
		job := jobs.WebhookDisabled{OrgID: org, WebhookID: webhookID, UserID: userID}
		if err := jobs.Enqueue(t.Context(), pool, jobs.KindWebhookDisabled, job, time.Time{}); err != nil {
			t.Fatal(err)
		}
		return box.Run(t)
	}
	off := webhook(false)

	sent := mails(off, owner.ID)
	if len(sent) != 1 || sent[0].To != owner.Email || !strings.Contains(sent[0].Text, mailbox.AppURL+"/settings/webhooks") {
		t.Errorf("switched off: %+v, want one email to the owner with the link", sent)
	}

	exec(`INSERT INTO organization_member (organization_id, user_id, role) VALUES ($1, $2, 'member')`, org, other.ID)
	for name, job := range map[string][2]string{
		"on again":           {webhook(true), owner.ID},
		"deleted":            {uuid.NewV4().String(), owner.ID},
		"no longer an admin": {off, other.ID},
	} {
		if got := mails(job[0], job[1]); len(got) != 0 {
			t.Errorf("%s: %+v, want no email", name, got)
		}
	}

	exec(`UPDATE organization_member SET role = 'admin' WHERE organization_id = $1 AND user_id = $2`, org, other.ID)
	exec(`UPDATE "user" SET archived_at = now() WHERE id = $1`, other.ID)
	if got := mails(off, other.ID); len(got) != 0 {
		t.Errorf("archived admin: %+v, want no email", got)
	}
}
