package queries

import (
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

// The times that the database writes are the same instants in any zone of its sessions.
func TestTimestamps_ZoneOfTheDatabase(t *testing.T) {
	pool := testutil.NewTestDB(t)
	_, err := pool.Exec(t.Context(), `DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET timezone = ''Asia/Tokyo''', current_database()); END $$`)
	if err != nil {
		t.Fatal(err)
	}
	pool.Reset() // a new session has the zone

	webhooks, org := NewWebhookQueries(pool), testutil.User1.OrganizationID
	hook := &models.Webhook{URL: "https://hook.example", Events: []string{"*"}, Enabled: true}
	if err := webhooks.CreateWebhook(t.Context(), org, hook); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := webhooks.MarkTriggered(t.Context(), org, hook.ID); err != nil {
		t.Fatalf("mark: %v", err)
	}
	got, err := webhooks.GetWebhook(t.Context(), org, hook.ID)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got.LastTriggeredAt == nil {
		t.Fatal("no time of the last try")
	}
	for name, at := range map[string]time.Time{"created_at": got.CreatedAt, "updated_at": got.UpdatedAt, "last_triggered_at": *got.LastTriggeredAt} {
		if d := time.Since(at); d < -time.Minute || d > time.Minute {
			t.Errorf("%s = %s, which is %s from now", name, at, d)
		}
	}

	var zoneless string
	err = pool.QueryRow(t.Context(), `
		SELECT coalesce(string_agg(table_name || '.' || column_name, ', '), '') FROM information_schema.columns
		WHERE table_schema = 'public' AND data_type = 'timestamp without time zone' AND table_name !~ 'db_version' -- not those of goose
	`).Scan(&zoneless)
	if err != nil || zoneless != "" {
		t.Errorf("columns without a zone: %s, %v", zoneless, err)
	}
}
