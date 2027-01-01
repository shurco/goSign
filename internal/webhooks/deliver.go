package webhooks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/netguard"
)

// Timeout is for a whole request. A receiver that is silent holds a runner of the queue for this long.
const Timeout = 15 * time.Second

// maxResponse is how many bytes of an answer stay in the log.
const maxResponse = 1024

// retryDelays are the pauses after the first and the following failed tries, the schedule of the
// specification: ten tries, the last one 75 hours after the first.
var retryDelays = [...]time.Duration{
	5 * time.Second, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 5 * time.Hour,
	10 * time.Hour, 14 * time.Hour, 20 * time.Hour, 24 * time.Hour,
}

const maxTries = len(retryDelays) + 1

// Deliver runs one try of a delivery. The job succeeds also if the receiver did not take the event:
// the next try is a new job. It fails only if the try could not be made or saved, and then the queue
// runs it again. With hideAnswers the log does not keep what receivers say: a server that may send into
// its internal network would show the answers of those hosts to administrators of organizations.
//
// ponytail: a delivery whose job fails all attempts of the queue stays pending and nothing wakes it.
// That needs a database that does not answer for a day.
func Deliver(pool *pgxpool.Pool, client *http.Client, hideAnswers bool) func(context.Context, jobs.Job, jobs.WebhookDelivery) error {
	return func(ctx context.Context, _ jobs.Job, p jobs.WebhookDelivery) error {
		q := queries.NewWebhookQueries(pool)
		d, err := q.GetDelivery(ctx, p.OrgID, p.DeliveryID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // the webhook is deleted, or the log is old
		}
		if err != nil {
			return err
		}
		if d.State != models.DeliveryPending || d.Tries != p.Try-1 {
			return nil // this try is saved: the job runs again
		}

		attempt := models.DeliveryAttempt{At: time.Now(), Manual: p.Manual}
		hook, err := q.WebhookForDelivery(ctx, p.OrgID, d.WebhookID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			attempt.Error = "the webhook is switched off"
			return giveUp(ctx, pool, d, attempt)
		case errors.Is(err, queries.ErrSecretUnreadable):
			// Not a fault of the receiver. The delivery stays pending, and the administrator of the
			// server sees the dead job: run again after the secret is entered, it sends the event.
			return jobs.Permanent(err)
		case err != nil:
			return err
		}

		attempt.Status, attempt.Response, err = post(ctx, client, hook, d, attempt.At)
		attempt.DurationMS = time.Since(attempt.At).Milliseconds()
		if hideAnswers && attempt.Status != 0 {
			attempt.Response, attempt.ResponseNotKept = "", true
		}
		if err != nil {
			if attempt.Status == 0 && ctx.Err() != nil {
				return err // the worker stops, the try does not count
			}
			attempt.Error = err.Error()
			logging.Log.Warn().Str("webhook_id", hook.ID).Str("delivery_id", d.ID).Int("try", p.Try).
				Str("reason", attempt.Error).Msg("A webhook delivery failed")
		}
		return save(context.WithoutCancel(ctx), pool, d, attempt)
	}
}

// giveUp ends a delivery that cannot be sent at all.
func giveUp(ctx context.Context, pool *pgxpool.Pool, d *models.WebhookDelivery, attempt models.DeliveryAttempt) error {
	d.State, d.Tries, d.NextAttemptAt = models.DeliveryFailed, d.Tries+1, nil
	d.Attempts = append(d.Attempts, attempt)
	err := queries.NewWebhookQueries(pool).SaveAttempt(ctx, d.OrganizationID, d)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

// save records a try and decides what comes next, in one transaction: the next try, or the end of
// the delivery and perhaps of the webhook.
func save(ctx context.Context, pool *pgxpool.Pool, d *models.WebhookDelivery, attempt models.DeliveryAttempt) error {
	gone := attempt.Status == http.StatusGone
	// A send by hand that fails, short of 410, leaves the schedule as it is.
	if attempt.Manual && attempt.Error != "" && !gone {
		d.Attempts = append(d.Attempts, attempt)
		err := queries.NewWebhookQueries(pool).LogAttempt(ctx, d.OrganizationID, d)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	d.Tries++
	d.Attempts = append(d.Attempts, attempt)
	d.NextAttemptAt = nil
	switch {
	case attempt.Error == "":
		d.State, d.DeliveredAt = models.DeliveryDelivered, &attempt.At
	case gone || d.Tries >= maxTries:
		d.State = models.DeliveryFailed
	default:
		delay := retryDelays[d.Tries-1]
		next := time.Now().Add(delay + rand.N(delay/10)) // those that failed together do not come back together
		d.NextAttemptAt = &next
	}

	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := queries.NewWebhookQueries(tx)
		if err := q.SaveAttempt(ctx, d.OrganizationID, d); err != nil {
			return err
		}
		switch {
		case d.State == models.DeliveryDelivered:
			return q.MarkTriggered(ctx, d.OrganizationID, d.WebhookID)
		case d.State == models.DeliveryPending:
			try := jobs.WebhookDelivery{OrgID: d.OrganizationID, DeliveryID: d.ID, Try: d.Tries + 1}
			return jobs.Enqueue(ctx, tx, jobs.KindWebhookDeliver, try, *d.NextAttemptAt)
		}
		if err := q.MarkFailed(ctx, d.OrganizationID, d.WebhookID); err != nil {
			return err
		}
		if gone {
			return q.DisableGone(ctx, d.OrganizationID, d.WebhookID, attempt.At)
		}
		return disableFailing(ctx, tx, d.OrganizationID, d.WebhookID, roundStart(d, attempt.At))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // saved by another run of the same job, or the webhook is deleted
	}
	return err
}

// roundStart is the time of the first try of the round that ends with the try at the given time.
// Sends by hand are in the log between the tries and are not tries of the round.
func roundStart(d *models.WebhookDelivery, last time.Time) time.Time {
	left := d.Tries
	for i := len(d.Attempts) - 1; i >= 0; i-- {
		if d.Attempts[i].Manual {
			continue
		}
		if left--; left == 0 {
			return d.Attempts[i].At
		}
	}
	// Sends by hand have pushed it out of the log. A round takes all its pauses at least.
	for _, delay := range retryDelays {
		last = last.Add(-delay)
	}
	return last
}

// disableFailing switches the webhook off if nothing has reached it since the time, and tells the
// owners and administrators of the organization.
func disableFailing(ctx context.Context, tx pgx.Tx, orgID, webhookID string, since time.Time) error {
	q := queries.NewWebhookQueries(tx)
	disabled, err := q.DisableFailing(ctx, orgID, webhookID, since)
	if err != nil || !disabled {
		return err
	}
	admins, err := q.WebhookAdmins(ctx, orgID)
	if err != nil {
		return err
	}
	for _, userID := range admins {
		mail := jobs.WebhookDisabled{OrgID: orgID, WebhookID: webhookID, UserID: userID}
		if err := jobs.Enqueue(ctx, tx, jobs.KindWebhookDisabled, mail, time.Time{}); err != nil {
			return err
		}
	}
	return nil
}

// post sends the body and returns the code and the start of the answer. Its errors are fit for the
// log: they have the code or the kind of the failure, and never the address, which can have a token,
// or what the receiver said. Redirects are not followed, see netguard.Client.
func post(ctx context.Context, client *http.Client, hook *models.Webhook, d *models.WebhookDelivery, at time.Time) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.URL, strings.NewReader(d.Payload))
	if err != nil {
		return 0, "", errors.New("the address is not a valid URL")
	}
	signature, err := sign(hook.Secret, d.EventID, at, d.Payload)
	if err != nil {
		return 0, "", err
	}
	if hook.PreviousSecret != "" {
		// A receiver accepts the request if it knows one of the two.
		previous, err := sign(hook.PreviousSecret, d.EventID, at, d.Payload)
		if err != nil {
			return 0, "", err
		}
		signature += " " + previous
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Firmisto-Webhook/1.0")
	req.Header.Set("webhook-id", d.EventID)
	req.Header.Set("webhook-timestamp", strconv.FormatInt(at.Unix(), 10))
	req.Header.Set("webhook-signature", signature)

	resp, err := client.Do(req)
	if err != nil {
		return 0, "", netguard.Describe(err)
	}
	defer func() { _ = resp.Body.Close() }()
	start, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	// The database refuses zero bytes and broken UTF-8.
	answer := strings.ReplaceAll(strings.ToValidUTF8(string(start), ""), "\x00", "")

	if resp.StatusCode/100 != 2 {
		return resp.StatusCode, answer, fmt.Errorf("the receiver answered %d", resp.StatusCode)
	}
	return resp.StatusCode, answer, nil
}
