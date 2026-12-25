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

// Every query about webhooks and keys refuses the id of another organization.
func TestSettingsQueries_ForeignOrg(t *testing.T) {
	pool := testutil.NewTestDB(t)
	webhooks, keys := NewWebhookQueries(pool), NewAPIKeyRepository(pool)
	owner, foreign := testutil.User1.OrganizationID, testutil.User2.OrganizationID

	hook := &models.Webhook{OrganizationID: foreign, URL: "https://hook.example", Events: []string{"*"}, Enabled: true}
	if err := webhooks.CreateWebhook(t.Context(), owner, hook); err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	key := &models.APIKey{OrganizationID: foreign, Name: "ci", KeyHash: uuid.NewString(), Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := keys.Create(t.Context(), owner, key); err != nil {
		t.Fatalf("create key: %v", err)
	}
	if hook.OrganizationID != owner || key.OrganizationID != owner {
		t.Error("the model chose the organization, want the parameter")
	}

	snapshot := func() (data string) {
		t.Helper()
		err := pool.QueryRow(t.Context(), `
			SELECT concat_ws(E'\n', (SELECT string_agg(w::text, E'\n') FROM webhook w), (SELECT string_agg(k::text, E'\n') FROM api_key k))
		`).Scan(&data)
		if err != nil {
			t.Fatalf("read data: %v", err)
		}
		return data
	}
	before := snapshot()

	for name, call := range map[string]func() error{
		"GetWebhook":         func() error { _, err := webhooks.GetWebhook(t.Context(), foreign, hook.ID); return err },
		"WebhookForDelivery": func() error { _, err := webhooks.WebhookForDelivery(t.Context(), foreign, hook.ID); return err },
		"UpdateWebhook": func() error {
			return webhooks.UpdateWebhook(t.Context(), foreign, &models.Webhook{ID: hook.ID, URL: "https://stolen.example"})
		},
		"DeleteWebhook":  func() error { return webhooks.DeleteWebhook(t.Context(), foreign, hook.ID) },
		"UpdateLastUsed": func() error { return keys.UpdateLastUsed(t.Context(), foreign, key.ID, time.Now()) },
		"SetEnabled":     func() error { return keys.SetEnabled(t.Context(), foreign, key.ID, false) },
		"Delete":         func() error { return keys.Delete(t.Context(), foreign, key.ID) },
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

func TestWebhook_MarkOwn(t *testing.T) {
	q := NewWebhookQueries(testutil.NewTestDB(t))
	org := testutil.User1.OrganizationID
	hook := &models.Webhook{URL: "https://hook.example", Events: []string{"*"}, Enabled: true}
	if err := q.CreateWebhook(t.Context(), org, hook); err != nil {
		t.Fatalf("create webhook: %v", err)
	}

	enable := func() error { hook.Enabled = true; return q.UpdateWebhook(t.Context(), org, hook) }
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
		{"enabled again", enable, 0, true}, // else the next failure would disable it
		{"failure after that", func() error { return q.MarkFailed(t.Context(), org, hook.ID, 2) }, 1, true},
		{"a change of an enabled one", enable, 1, true},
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
