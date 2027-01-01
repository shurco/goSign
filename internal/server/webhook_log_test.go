package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

const webhooksPath = "/v1/settings/webhooks/"

// deliveryID is the only delivery of the webhook.
func (a accessApp) deliveryID(t *testing.T, hookID string) string {
	t.Helper()

	var id string
	if err := a.pool.QueryRow(t.Context(), `SELECT id FROM webhook_delivery WHERE webhook_id = $1`, hookID).Scan(&id); err != nil {
		t.Fatalf("read the delivery: %v", err)
	}
	return id
}

// A replay keeps the header webhook-id: the receiver knows the event again.
func TestReplay_SameEventID(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	receiver.answer("/a", http.StatusInternalServerError)
	app.finishDocument(t)
	app.runWebhooks(t, 0)
	first := receiver.one(t)

	owner := as(t, testutil.User1, "")
	replay := webhooksPath + hook + "/deliveries/" + app.deliveryID(t, hook) + "/replay"
	receiver.answer("/a", http.StatusOK)
	// It waits for its next try first, and has arrived the second time.
	for _, step := range []string{"a waiting delivery", "a delivered one"} {
		app.assert(t, owner, http.MethodPost, replay, "", http.StatusOK, "")
		app.runJobs(t)
		if again := receiver.one(t); again.ID != first.ID || again.Body != first.Body {
			t.Errorf("%s: %+v, want the id and the body of %+v", step, again, first)
		}
		if s := app.deliveryState(t, hook); s.State != "delivered" {
			t.Errorf("%s: %+v, want it delivered", step, s)
		}
	}
}

func TestReplaySince_OnlyFailed(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	app.exec(t, `
		INSERT INTO webhook_delivery (organization_id, webhook_id, event_id, event_type, payload, state, created_at)
		SELECT $1, $2, v.id, 'ping', '{}', v.state, now() - v.age::interval
		FROM (VALUES ('failed', 'failed', '1 hour'), ('delivered', 'delivered', '1 hour'), ('old', 'failed', '72 hours'))
			v (id, state, age)
	`, testutil.User1.OrganizationID, hook)

	got := app.send(t, as(t, testutil.User1, ""), http.MethodPost, webhooksPath+hook+"/replay",
		`{"since":"`+hoursAgo(24)+`"}`)
	if got.status != http.StatusOK || !strings.Contains(got.body, `"replayed":1`) {
		t.Fatalf("replay: %d %s, want one", got.status, got.body)
	}
	app.runJobs(t)
	if sent := receiver.one(t); sent.ID != "failed" {
		t.Errorf("sent %q, want only the failed one of the last day", sent.ID)
	}
}

// After a rotation the deliveries carry the signatures of both secrets for a day.
func TestRotateSecret_TwoSignatures(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	owner := as(t, testutil.User1, "")

	rotated := app.send(t, owner, http.MethodPost, webhooksPath+hook+"/rotate-secret", "")
	var made struct{ Secret string }
	if err := json.Unmarshal(rotated.Data, &made); err != nil || !strings.HasPrefix(made.Secret, "whsec_") {
		t.Fatalf("rotate: %d %s, want a new secret", rotated.status, rotated.body)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(made.Secret, "whsec_"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	signed := func(d delivery, key []byte) string {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(d.ID + "." + d.Timestamp + "." + d.Body))
		return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}

	ping := func() delivery {
		app.assert(t, owner, http.MethodPost, webhooksPath+hook+"/test", "", http.StatusOK, "")
		app.runJobs(t)
		return receiver.one(t)
	}
	if d := ping(); d.Signature != signed(d, key)+" "+signed(d, []byte(hookSecret)) {
		t.Errorf("signature = %q, want the new one and the one before", d.Signature)
	}
	app.exec(t, `UPDATE webhook SET previous_secret_until = now() - interval '1 second'`)
	if d := ping(); d.Signature != signed(d, key) {
		t.Errorf("signature after a day = %q, want only the new one", d.Signature)
	}
}

// A secret typed into the form ends the signature of the one before a rotation.
func TestRotateSecret_EditEndsPrevious(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	owner := as(t, testutil.User1, "")

	app.assert(t, owner, http.MethodPost, webhooksPath+hook+"/rotate-secret", "", http.StatusOK, "")
	app.assert(t, owner, http.MethodPut, webhooksPath+hook,
		`{"url":"`+receiver.URL+`/a","events":["*"],"secret":"typed"}`, http.StatusOK, "")
	app.assert(t, owner, http.MethodPost, webhooksPath+hook+"/test", "", http.StatusOK, "")
	app.runJobs(t)

	if d := receiver.one(t); strings.Contains(d.Signature, " ") {
		t.Errorf("signature = %q, want only that of the typed secret", d.Signature)
	}
}

// The log comes in parts.
func TestWebhookLog_Cursor(t *testing.T) {
	app := newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, "https://hook.example")
	app.exec(t, `
		INSERT INTO webhook_delivery (organization_id, webhook_id, event_id, event_type, payload, created_at)
		SELECT $1, $2, 'event' || n, 'ping', '{}', now() - n * interval '1 minute' FROM generate_series(1, 3) n
	`, testutil.User1.OrganizationID, hook)

	part := func(cursor string) (events []string, next string) {
		got := app.send(t, as(t, testutil.User1, ""), http.MethodGet, webhooksPath+hook+"/deliveries?limit=2&cursor="+cursor, "")
		var list struct {
			Items []struct {
				EventID string `json:"event_id"`
			}
			NextCursor string `json:"next_cursor"`
		}
		if err := json.Unmarshal(got.Data, &list); err != nil || got.status != http.StatusOK {
			t.Fatalf("list: %d %s", got.status, got.body)
		}
		for _, item := range list.Items {
			events = append(events, item.EventID)
		}
		return events, list.NextCursor
	}
	first, cursor := part("")
	second, end := part(cursor)
	if !slices.Equal(first, []string{"event1", "event2"}) || !slices.Equal(second, []string{"event3"}) || end != "" {
		t.Errorf("parts = %q, %q, next %q, want all three, the newest first", first, second, end)
	}
}

// useReceiver allows a private network, so the log of this server keeps no answers, also those that
// were kept before.
func TestWebhookLog_HidesAnswers(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	app.finishDocument(t)
	app.runWebhooks(t, 0)
	app.exec(t, `UPDATE webhook_delivery SET attempts = attempts || '[{"status":200,"response":"kept before"}]'::jsonb`)

	got := app.send(t, as(t, testutil.User1, ""), http.MethodGet, webhooksPath+hook+"/deliveries/"+app.deliveryID(t, hook), "")
	if got.status != http.StatusOK || !strings.Contains(got.body, `"response_not_kept":true`) {
		t.Fatalf("delivery: %d %s, want it without answers", got.status, got.body)
	}
	for _, answer := range []string{"words of the receiver", "kept before"} {
		if strings.Contains(got.body, answer) {
			t.Errorf("%q is in %s", answer, got.body)
		}
	}
}

// A delivery is found only under its own webhook.
func TestWebhookLog_OtherWebhook(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	app.finishDocument(t)
	app.runWebhooks(t, 0)
	other := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/b")

	path := webhooksPath + other + "/deliveries/" + app.deliveryID(t, hook)
	owner := as(t, testutil.User1, "")
	app.assert(t, owner, http.MethodGet, path, "", http.StatusNotFound, "not_found")
	app.assert(t, owner, http.MethodPost, path+"/replay", "", http.StatusNotFound, "not_found")
}

func hoursAgo(hours int) string {
	return time.Now().Add(-time.Duration(hours) * time.Hour).Format(time.RFC3339)
}
