package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/netguard"
)

const (
	// webhookTimeout is for a whole request. A receiver that is silent holds a runner of the queue
	// for this long, seven times for each event.
	webhookTimeout = 10 * time.Second
	// webhookDisableAfter is how many deliveries must fail for good, one after another, to disable
	// a webhook.
	webhookDisableAfter = 10
)

// errGone is the wish of a receiver to get nothing any more.
var errGone = errors.New("the receiver answered 410, so the webhook is disabled")

// webhookBody is what a receiver gets. The signature covers the id too.
type webhookBody struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Timestamp time.Time      `json:"timestamp"`
	Data      map[string]any `json:"data"`
}

// webhookEvent makes one delivery for each webhook that wants the event. If it runs again, the
// deliveries that exist stay as they are.
func webhookEvent(ctx context.Context, _ jobs.Job, p jobs.WebhookEvent) error {
	hooks, err := queries.NewWebhookQueries(queries.DB.Pool).EnabledWebhooksForEvent(ctx, p.OrgID, p.Type)
	if err != nil || len(hooks) == 0 {
		return err
	}
	body, err := json.Marshal(webhookBody{ID: p.EventID, Type: p.Type, Timestamp: p.OccurredAt, Data: p.Data})
	if err != nil {
		return jobs.Permanent(err)
	}
	return pgx.BeginFunc(ctx, queries.DB.Pool, func(tx pgx.Tx) error {
		for _, id := range hooks {
			delivery := jobs.WebhookDelivery{OrgID: p.OrgID, WebhookID: id, EventID: p.EventID, Body: string(body)}
			if err := jobs.Enqueue(ctx, tx, jobs.KindWebhookDeliver, delivery, time.Time{}); err != nil {
				return err
			}
		}
		return nil
	})
}

// deliverWebhook sends an event to one webhook and counts the deliveries that fail for good.
func deliverWebhook(client *http.Client) func(context.Context, jobs.Job, jobs.WebhookDelivery) error {
	return func(ctx context.Context, job jobs.Job, p jobs.WebhookDelivery) error {
		hooks := queries.NewWebhookQueries(queries.DB.Pool)
		hook, err := hooks.WebhookForDelivery(ctx, p.OrgID, p.WebhookID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil // deleted or disabled, or the organization is archived
		case errors.Is(err, queries.ErrSecretUnreadable):
			return jobs.Permanent(err) // not a fault of the receiver, so it is not counted
		case err != nil:
			return err
		}

		sent := post(ctx, client, hook.URL, hook.Secret, p)
		var result error // of the bookkeeping: it must not repeat a delivery
		switch {
		case sent == nil:
			result = hooks.MarkTriggered(context.WithoutCancel(ctx), p.OrgID, p.WebhookID)
		case errors.Is(sent, errGone):
			result = hooks.MarkFailed(ctx, p.OrgID, p.WebhookID, 1)
		case ctx.Err() == nil && jobs.IsFinal(job, sent): // a worker that stops gives the attempt back
			result = hooks.MarkFailed(ctx, p.OrgID, p.WebhookID, webhookDisableAfter)
		}
		if result != nil {
			logging.Log.Error().Err(result).Str("webhook_id", p.WebhookID).Msg("Failed to record the result of a webhook")
		}
		if sent != nil {
			return fmt.Errorf("webhook %s: %w", p.WebhookID, sent)
		}
		return nil
	}
}

// post sends the body. Its errors are fit for the log: they have the code of the answer or the kind of
// the failure, and never the address, which can have a token, or what the receiver said.
func post(ctx context.Context, client *http.Client, address, secret string, p jobs.WebhookDelivery) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(p.Body))
	if err != nil {
		return jobs.Permanent(errors.New("the address is not a valid URL"))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "goSign-Webhook/1.0")
	req.Header.Set("X-Webhook-Delivery", p.EventID)
	req.Header.Set("X-Webhook-Signature", sign(p.Body, secret))

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", req.URL.Hostname(), connectionError(err))
	}
	_ = resp.Body.Close()

	switch {
	case resp.StatusCode/100 == 2:
		return nil
	case resp.StatusCode == http.StatusGone:
		return jobs.Permanent(errGone)
	case resp.StatusCode/100 == 3:
		return jobs.Permanent(fmt.Errorf("the receiver answered %d, and redirects are not followed", resp.StatusCode))
	default:
		return fmt.Errorf("the receiver answered %d", resp.StatusCode)
	}
}

// connectionError replaces the text of Go, which has the address and what its host resolved to.
func connectionError(err error) error {
	if errors.Is(err, netguard.ErrForbidden) {
		return jobs.Permanent(netguard.ErrForbidden)
	}
	if failure, ok := errors.AsType[*url.Error](err); ok && failure.Timeout() {
		return fmt.Errorf("no answer in %s", webhookTimeout)
	}
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return errors.New("the name of the host cannot be resolved")
	}
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return errors.New("the certificate is not valid")
	}
	return errors.New("the connection failed")
}

// sign returns the HMAC-SHA256 of the body in hex.
func sign(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}
