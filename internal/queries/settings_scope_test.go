package queries

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

// Every query about webhooks, keys and e-mail templates refuses the id of another organization.
func TestSettingsQueries_ForeignOrg(t *testing.T) {
	pool := testutil.NewTestDB(t)
	webhooks, keys, templates := NewWebhookQueries(pool), NewAPIKeyRepository(pool), &EmailTemplateQueries{Pool: pool}
	owner, foreign := testutil.User1.OrganizationID, testutil.User2.OrganizationID

	hook := &models.Webhook{OrganizationID: foreign, URL: "https://hook.example", Events: []string{"*"}, Enabled: true}
	if err := webhooks.CreateWebhook(t.Context(), owner, hook); err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	key := &models.APIKey{OrganizationID: foreign, Name: "ci", KeyHash: uuid.NewString(), Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := keys.Create(t.Context(), owner, key); err != nil {
		t.Fatalf("create key: %v", err)
	}
	template := &models.EmailTemplate{OrganizationID: &foreign, Name: "private", Content: "original"}
	if err := templates.CreateEmailTemplate(t.Context(), owner, template); err != nil {
		t.Fatalf("create template: %v", err)
	}
	if hook.OrganizationID != owner || key.OrganizationID != owner || *template.OrganizationID != owner {
		t.Error("the model chose the organization, want the parameter")
	}

	snapshot := func() (data string) {
		t.Helper()
		err := pool.QueryRow(t.Context(), `
			SELECT concat_ws(E'\n', (SELECT string_agg(w::text, E'\n') FROM webhook w), (SELECT string_agg(k::text, E'\n') FROM api_key k),
				(SELECT string_agg(e::text, E'\n' ORDER BY id) FROM email_template e))
		`).Scan(&data)
		if err != nil {
			t.Fatalf("read data: %v", err)
		}
		return data
	}
	before := snapshot()

	for name, call := range map[string]func() error{
		"GetWebhook": func() error { _, err := webhooks.GetWebhook(t.Context(), foreign, hook.ID); return err },
		"UpdateWebhook": func() error {
			return webhooks.UpdateWebhook(t.Context(), foreign, &models.Webhook{ID: hook.ID, URL: "https://stolen.example"})
		},
		"DeleteWebhook":        func() error { return webhooks.DeleteWebhook(t.Context(), foreign, hook.ID) },
		"UpdateLastUsed":       func() error { return keys.UpdateLastUsed(t.Context(), foreign, key.ID, time.Now()) },
		"SetEnabled":           func() error { return keys.SetEnabled(t.Context(), foreign, key.ID, false) },
		"Delete":               func() error { return keys.Delete(t.Context(), foreign, key.ID) },
		"GetEmailTemplateByID": func() error { _, err := templates.GetEmailTemplateByID(t.Context(), foreign, template.ID); return err },
		"UpdateEmailTemplate": func() error {
			return templates.UpdateEmailTemplate(t.Context(), foreign, template.ID, &models.EmailTemplate{Content: "stolen"})
		},
		"DeleteEmailTemplate": func() error { return templates.DeleteEmailTemplate(t.Context(), foreign, template.ID) },
	} {
		if err := call(); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s: %v, want no rows", name, err)
		}
	}
	// A delivery records its result only in a webhook of the organization of the event.
	if err := errors.Join(webhooks.MarkTriggered(t.Context(), foreign, hook.ID), webhooks.MarkFailed(t.Context(), foreign, hook.ID, 1)); err != nil {
		t.Errorf("mark: %v", err)
	}
	if snapshot() != before {
		t.Error("a query with a foreign organization changed the data")
	}

	for name, count := range map[string]func(orgID string) (int, error){
		"ListWebhooks": func(orgID string) (int, error) {
			l, err := webhooks.ListWebhooks(t.Context(), orgID)
			return len(l), err
		},
		"EnabledWebhooksForEvent": func(orgID string) (int, error) {
			l, err := webhooks.EnabledWebhooksForEvent(t.Context(), orgID, "submission.completed")
			return len(l), err
		},
		"List": func(orgID string) (int, error) { l, err := keys.List(t.Context(), orgID); return len(l), err },
	} {
		for orgID, want := range map[string]int{owner: 1, foreign: 0} {
			if got, err := count(orgID); err != nil || got != want {
				t.Errorf("%s(%s) = %d, %v, want %d", name, orgID, got, err, want)
			}
		}
	}
}

// Nobody changes a system template through an organization, also with an empty one.
func TestSystemEmailTemplate_ReadOnly(t *testing.T) {
	q := &EmailTemplateQueries{Pool: testutil.NewTestDB(t)}
	org := testutil.User1.OrganizationID
	system, err := q.GetEmailTemplate(t.Context(), "", "invitation", "en")
	if err != nil {
		t.Fatalf("get system template: %v", err)
	}

	for _, orgID := range []string{org, ""} {
		if err := q.UpdateEmailTemplate(t.Context(), orgID, system.ID, &models.EmailTemplate{Content: "stolen"}); err == nil {
			t.Errorf("organization %q changed a system template", orgID)
		}
		if err := q.DeleteEmailTemplate(t.Context(), orgID, system.ID); err == nil {
			t.Errorf("organization %q deleted a system template", orgID)
		}
	}
	if got, err := q.GetEmailTemplateByID(t.Context(), org, system.ID); err != nil || got.Content != system.Content {
		t.Errorf("system template = %v, %v, want it unchanged", got, err)
	}
}

func TestWebhook_MarkOwn(t *testing.T) {
	q := NewWebhookQueries(testutil.NewTestDB(t))
	org := testutil.User1.OrganizationID
	hook := &models.Webhook{URL: "https://hook.example", Events: []string{"*"}, Enabled: true}
	if err := q.CreateWebhook(t.Context(), org, hook); err != nil {
		t.Fatalf("create webhook: %v", err)
	}

	for _, step := range []struct {
		name     string
		mark     func() error
		failures int
		enabled  bool
	}{
		{"first failure", func() error { return q.MarkFailed(t.Context(), org, hook.ID, 2) }, 1, true},
		{"success", func() error { return q.MarkTriggered(t.Context(), org, hook.ID) }, 0, true},
		{"failure again", func() error { return q.MarkFailed(t.Context(), org, hook.ID, 2) }, 1, true},
		{"too many failures", func() error { return q.MarkFailed(t.Context(), org, hook.ID, 2) }, 2, false},
	} {
		if err := step.mark(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		got, err := q.GetWebhook(t.Context(), org, hook.ID)
		if err != nil || got.FailureCount != step.failures || got.Enabled != step.enabled {
			t.Errorf("%s: %+v, %v, want %d failures, enabled = %t", step.name, got, err, step.failures, step.enabled)
		}
	}
}
