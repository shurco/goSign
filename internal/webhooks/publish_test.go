package webhooks

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

func TestPublish_Body(t *testing.T) {
	b := newBench(t)
	p := b.publish("doc:2")
	b.publish("doc:2") // published again: nothing new

	d := b.delivery(p)
	var got struct {
		ID, Type string
		Data     map[string]any
	}
	if err := json.Unmarshal([]byte(d.Payload), &got); err != nil || got.ID != "doc:2" || got.Type != "document.sent" || got.Data["seq"] != 2.0 {
		t.Errorf("body = %s, %v, want the id, the type and data.seq", d.Payload, err)
	}
	if n := b.count(jobsOfKind, jobs.KindWebhookDeliver); n != 1 || d.State != models.DeliveryPending {
		t.Errorf("%d jobs, state %s, want one pending delivery", n, d.State)
	}
}

func TestPing(t *testing.T) {
	b := newBench(t)
	if _, err := Ping(t.Context(), b.pool, testutil.User2.OrganizationID, b.hook); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("ping of a foreign organization: %v, want no rows", err)
	}
	id, err := Ping(t.Context(), b.pool, b.org, b.hook)
	if err != nil {
		t.Fatal(err)
	}
	var p jobs.WebhookDelivery
	if err := b.pool.QueryRow(t.Context(), `SELECT payload FROM job WHERE kind = $1`, jobs.KindWebhookDeliver).Scan(&p); err != nil {
		t.Fatal(err)
	}
	b.try(p)
	if p.DeliveryID != id {
		t.Errorf("ping returned %s, its job has %s", id, p.DeliveryID)
	}
	if len(b.got) != 1 || !strings.HasPrefix(b.got[0], "ping_") || !strings.Contains(b.got[0], `"type":"ping"`) {
		t.Errorf("requests = %q, want one ping", b.got)
	}
}

func TestPurge_OldSecrets(t *testing.T) {
	b := newBench(t)
	b.exec(`UPDATE webhook SET previous_secret = 'sealed', previous_secret_until = now() - interval '1 minute'`)
	if err := Purge(t.Context(), b.pool); err != nil {
		t.Fatal(err)
	}
	if n := b.count(`SELECT count(*) FROM webhook WHERE previous_secret = ''`); n != 1 {
		t.Error("the secret of a finished day is kept")
	}
}

func TestPing_Disabled(t *testing.T) {
	b := newBench(t)
	b.exec(`UPDATE webhook SET enabled = false`)
	if _, err := Ping(t.Context(), b.pool, b.org, b.hook); !errors.Is(err, ErrDisabled) {
		t.Errorf("ping of a webhook that is off: %v, want ErrDisabled", err)
	}
	if n := b.count(`SELECT count(*) FROM webhook_delivery`); n != 0 {
		t.Errorf("%d deliveries, want none", n)
	}
}

func TestPurge(t *testing.T) {
	b := newBench(t)
	old, kept := b.publish("doc:2"), b.publish("doc:3")
	b.exec(`UPDATE webhook_delivery SET created_at = now() - interval '31 days' WHERE id = $1`, old.DeliveryID)
	b.exec(`UPDATE webhook_delivery SET created_at = now() - interval '29 days' WHERE id = $1`, kept.DeliveryID)
	if err := Purge(t.Context(), b.pool); err != nil {
		t.Fatal(err)
	}
	if n := b.count(`SELECT count(*) FROM webhook_delivery`); n != 1 {
		t.Errorf("%d deliveries, want the one of 29 days", n)
	}
	b.try(old) // its job finds nothing
	if len(b.got) != 0 {
		t.Errorf("requests = %q, want none", b.got)
	}
}
