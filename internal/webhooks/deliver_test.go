package webhooks

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// bench is a webhook of User1 and a receiver that answers with status and counts what it gets.
type bench struct {
	t      *testing.T
	pool   *pgxpool.Pool
	hook   string
	org    string
	status int
	got    []string // the header webhook-id and the body of each request
	send   func(context.Context, jobs.Job, jobs.WebhookDelivery) error
}

func newBench(t *testing.T) *bench {
	t.Helper()

	b := &bench{t: t, pool: testutil.NewTestDB(t), org: testutil.User1.OrganizationID, status: http.StatusOK}
	hook := &models.Webhook{URL: "https://hook.example", Events: []string{"*"}, Secret: NewSecret(), Enabled: true}
	if err := queries.NewWebhookQueries(b.pool).CreateWebhook(t.Context(), b.org, hook); err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	b.hook = hook.ID
	b.exec(`UPDATE webhook SET updated_at = now() - interval '2 hours'`) // the clocks of the database and the test can differ
	client := &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		sent, _ := io.ReadAll(r.Body)
		b.got = append(b.got, r.Header.Get("webhook-id")+" "+string(sent))
		return &http.Response{StatusCode: b.status, Body: io.NopCloser(strings.NewReader("noted\x00")), Request: r}, nil
	})}
	b.send = Deliver(b.pool, client, false)
	return b
}

// publish stores one delivery and returns the job of its first try.
func (b *bench) publish(eventID string) jobs.WebhookDelivery {
	b.t.Helper()

	err := Publish(b.t.Context(), b.pool, jobs.WebhookEvent{EventID: eventID, OrgID: b.org, Type: "document.sent", Seq: 2, OccurredAt: time.Now()})
	if err != nil {
		b.t.Fatalf("publish: %v", err)
	}
	p := jobs.WebhookDelivery{OrgID: b.org, Try: 1}
	if err := b.pool.QueryRow(b.t.Context(), `SELECT id FROM webhook_delivery WHERE event_id = $1`, eventID).Scan(&p.DeliveryID); err != nil {
		b.t.Fatalf("read the delivery: %v", err)
	}
	return p
}

func (b *bench) try(p jobs.WebhookDelivery) {
	b.t.Helper()

	if err := b.send(b.t.Context(), jobs.Job{Attempt: 1}, p); err != nil {
		b.t.Fatalf("try %d: %v", p.Try, err)
	}
}

func (b *bench) delivery(p jobs.WebhookDelivery) *models.WebhookDelivery {
	b.t.Helper()

	d, err := queries.NewWebhookQueries(b.pool).GetDelivery(b.t.Context(), b.org, p.DeliveryID)
	if err != nil {
		b.t.Fatalf("get delivery: %v", err)
	}
	return d
}

func (b *bench) webhook() *models.Webhook {
	b.t.Helper()

	hook, err := queries.NewWebhookQueries(b.pool).GetWebhook(b.t.Context(), b.org, b.hook)
	if err != nil {
		b.t.Fatalf("get webhook: %v", err)
	}
	return hook
}

func (b *bench) count(query string, args ...any) (n int) {
	b.t.Helper()

	if err := b.pool.QueryRow(b.t.Context(), query, args...).Scan(&n); err != nil {
		b.t.Fatalf("count: %v", err)
	}
	return n
}

func (b *bench) exec(query string, args ...any) {
	b.t.Helper()

	if _, err := b.pool.Exec(b.t.Context(), query, args...); err != nil {
		b.t.Fatalf("exec: %v", err)
	}
}

const jobsOfKind = `SELECT count(*) FROM job WHERE kind = $1`

// Ten tries with growing pauses, the last one about 75 hours after the first. Then the webhook is
// switched off and the people who look after it hear about it.
func TestDeliver_Schedule(t *testing.T) {
	b := newBench(t)
	b.exec(`INSERT INTO organization_member (organization_id, user_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'member')`,
		b.org, testutil.User2.ID, testutil.AdminUser.ID)
	// An archived administrator hears nothing.
	b.exec(`
		WITH gone AS (
			INSERT INTO "user" (first_name, last_name, email, password, role, archived_at)
			VALUES ('Old', 'Admin', 'old@firmisto.local', 'x', 1, now()) RETURNING id
		)
		INSERT INTO organization_member (organization_id, user_id, role) SELECT $1, id, 'admin' FROM gone`, b.org)
	b.status = http.StatusInternalServerError
	p := b.publish("doc:2")

	var total time.Duration
	for try := 1; try <= maxTries; try++ {
		p.Try = try
		before := time.Now()
		b.try(p)
		d := b.delivery(p)
		if d.Tries != try || len(d.Attempts) != try || d.Attempts[try-1].Status != 500 || d.Attempts[try-1].Response != "noted" {
			t.Fatalf("after try %d: %+v", try, d)
		}
		if try == maxTries {
			break
		}
		delay := retryDelays[try-1]
		total += delay
		if wait := d.NextAttemptAt.Sub(before); d.State != models.DeliveryPending || wait < delay || wait > delay+delay/10+time.Minute {
			t.Errorf("after try %d: %s, next in %v, want %v", try, d.State, wait, delay)
		}
		if !b.webhook().Enabled {
			t.Fatalf("after try %d the webhook is off", try)
		}
	}

	if total < 75*time.Hour || total > 76*time.Hour || maxTries != 10 {
		t.Errorf("%d tries over %v, want 10 over 75 hours", maxTries, total)
	}
	d, hook := b.delivery(p), b.webhook()
	if d.State != models.DeliveryFailed || d.NextAttemptAt != nil || hook.Enabled || hook.DisabledReason != "failing" || hook.FailureCount != 1 {
		t.Errorf("delivery %s, webhook %+v, want a failed one and the webhook off", d.State, hook)
	}
	if n := b.count(jobsOfKind, jobs.KindWebhookDeliver); n != maxTries {
		t.Errorf("%d delivery jobs, want %d", n, maxTries)
	}
	if n := b.count(jobsOfKind, jobs.KindWebhookDisabled); n != 2 {
		t.Errorf("%d emails, want one to the owner and one to the administrator", n)
	}
}

// A webhook that something has reached in the window stays on.
func TestDeliver_SuccessInWindow(t *testing.T) {
	b := newBench(t)
	b.status = http.StatusInternalServerError
	broken := b.publish("doc:2")
	b.try(broken)
	b.exec(`UPDATE webhook_delivery SET attempts = jsonb_set(attempts, '{0,at}', to_jsonb(now() - interval '1 hour'))`)
	b.status = http.StatusOK
	b.try(b.publish("doc:3"))

	b.status = http.StatusInternalServerError
	for broken.Try = 2; broken.Try <= maxTries; broken.Try++ {
		b.try(broken)
	}
	if hook := b.webhook(); !hook.Enabled || hook.FailureCount != 1 || b.count(jobsOfKind, jobs.KindWebhookDisabled) != 0 {
		t.Errorf("webhook = %+v, want it on, without an email", hook)
	}
}

func TestDeliver_Gone410(t *testing.T) {
	b := newBench(t)
	b.status = http.StatusGone
	p := b.publish("doc:2")
	later := b.publish("doc:3")
	b.try(p)

	hook, d := b.webhook(), b.delivery(p)
	if hook.Enabled || hook.DisabledReason != "gone" || d.State != models.DeliveryFailed || d.NextAttemptAt != nil {
		t.Errorf("webhook %+v, delivery %+v, want both at an end", hook, d)
	}
	if n := b.count(jobsOfKind, jobs.KindWebhookDisabled); n != 0 {
		t.Errorf("%d emails, want none: the receiver asked for it", n)
	}
	// What waited for the webhook ends without a request.
	b.try(later)
	if d := b.delivery(later); d.State != models.DeliveryFailed || len(b.got) != 1 {
		t.Errorf("delivery %+v after %d requests, want it failed and not sent", d, len(b.got))
	}
}

// The worker dies before it saves the try: the next one sends the same. If the try is saved, a job
// that runs again sends nothing.
func TestDeliver_WorkerRestart(t *testing.T) {
	b := newBench(t)
	p := b.publish("doc:2")
	b.try(p)
	b.try(p)
	if len(b.got) != 1 {
		t.Fatalf("%d requests after a saved try, want 1", len(b.got))
	}

	b.exec(`UPDATE webhook_delivery SET state = 'pending', tries = 0, attempts = '[]', delivered_at = NULL`)
	b.try(p)
	if len(b.got) != 2 || b.got[0] != b.got[1] {
		t.Errorf("requests = %q, want the same twice", b.got)
	}
}

// "Send now" on a waiting delivery is no try of the schedule, however often it is pressed.
func TestReplay_WaitingKeepsSchedule(t *testing.T) {
	b := newBench(t)
	b.status = http.StatusInternalServerError
	p := b.publish("doc:2")
	b.try(p)
	waiting := b.delivery(p)

	if err := Replay(t.Context(), b.pool, b.org, b.hook, p.DeliveryID); err != nil {
		t.Fatal(err)
	}
	var byHand jobs.WebhookDelivery
	if err := b.pool.QueryRow(t.Context(), `SELECT payload FROM job WHERE payload->>'manual' = 'true'`).Scan(&byHand); err != nil {
		t.Fatalf("the job of the send by hand: %v", err)
	}
	if byHand.Try != 2 {
		t.Errorf("job = %+v, want the try that waits", byHand)
	}
	queued := b.count(jobsOfKind, jobs.KindWebhookDeliver)
	for range maxTries {
		b.try(byHand)
	}

	d := b.delivery(p)
	if d.State != models.DeliveryPending || d.Tries != 1 || !d.NextAttemptAt.Equal(*waiting.NextAttemptAt) {
		t.Errorf("delivery = %+v, want it to wait as before", d)
	}
	if !b.webhook().Enabled || b.count(jobsOfKind, jobs.KindWebhookDeliver) != queued {
		t.Error("want the webhook on and no new job")
	}

	// The sends by hand have filled the log. The schedule still ends after its own tries.
	b.exec(`UPDATE webhook SET updated_at = now() - interval '80 hours'`)
	for p.Try = 2; p.Try <= maxTries; p.Try++ {
		b.try(p)
	}
	if d, hook := b.delivery(p), b.webhook(); d.State != models.DeliveryFailed || hook.Enabled {
		t.Errorf("delivery %s, webhook on %t, want both at an end", d.State, hook.Enabled)
	}
}

func TestRoundStart(t *testing.T) {
	now := time.Now()
	at := func(hours int, manual bool) models.DeliveryAttempt {
		return models.DeliveryAttempt{At: now.Add(-time.Duration(hours) * time.Hour), Manual: manual}
	}
	d := &models.WebhookDelivery{Tries: 2, Attempts: []models.DeliveryAttempt{at(90, false), at(80, false), at(70, true), at(0, false)}}
	if got := roundStart(d, now); !got.Equal(d.Attempts[1].At) {
		t.Errorf("start = %v, want the first of the two tries, not the send by hand", now.Sub(got))
	}
	d.Attempts = d.Attempts[2:]
	if got := now.Sub(roundStart(d, now)); got < 75*time.Hour {
		t.Errorf("start %v ago with the first try out of the log, want the whole window", got)
	}
}

// A server that may send into its internal network keeps no answer of any receiver.
func TestDeliver_HiddenAnswer(t *testing.T) {
	b := newBench(t)
	p := b.publish("doc:2")
	client := &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("inside")), Request: r}, nil
	})}
	if err := Deliver(b.pool, client, true)(t.Context(), jobs.Job{Attempt: 1}, p); err != nil {
		t.Fatal(err)
	}
	got := b.delivery(p).Attempts[0]
	if got.Response != "" || !got.ResponseNotKept || got.Status != http.StatusOK {
		t.Errorf("try = %+v, want the code and no answer", got)
	}
}

// The receiver wants nothing more, and the worker stops at the moment of its answer.
func TestDeliver_GoneWhileStopping(t *testing.T) {
	b := newBench(t)
	p := b.publish("doc:2")
	ctx, stop := context.WithCancel(t.Context())
	client := &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		stop()
		return &http.Response{StatusCode: http.StatusGone, Body: http.NoBody, Request: r}, nil
	})}
	if err := Deliver(b.pool, client, false)(ctx, jobs.Job{Attempt: 1}, p); err != nil {
		t.Fatal(err)
	}
	if b.webhook().Enabled {
		t.Error("the webhook is on, want it disabled")
	}
}

// The worker stops before the answer: the try does not count, and the queue gives the job back.
func TestDeliver_StoppedBeforeAnswer(t *testing.T) {
	b := newBench(t)
	p := b.publish("doc:2")
	ctx, stop := context.WithCancel(t.Context())
	client := &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		stop()
		return nil, r.Context().Err()
	})}
	if err := Deliver(b.pool, client, false)(ctx, jobs.Job{Attempt: 1}, p); err == nil {
		t.Error("no error, so the job is done and nothing sends the event")
	}
	if d := b.delivery(p); d.Tries != 0 || d.State != models.DeliveryPending {
		t.Errorf("delivery = %+v, want it untouched", d)
	}
}
