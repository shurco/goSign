package jobs

import (
	"context"
	"strconv"
	"strings"
	"time"
	"uuid"
)

// The kinds of jobs and what is in their payloads. A payload names people and documents by id: the
// handler reads the rest when it runs, also the secret address of a signing link.
const (
	KindVerifyEmail    = "auth.verify_email"
	KindPasswordReset  = "auth.password_reset"
	KindChangeEmail    = "auth.change_email"
	KindEmailChanged   = "auth.email_changed"
	KindInvite         = "org.invite"
	KindMail           = "mail.send"
	KindSMS            = "sms.send"
	KindWebhookEvent   = "webhook.event"
	KindWebhookDeliver = "webhook.deliver"
	KindDocumentExpire = "document.expire"
	KindSigningNotify  = "signing.notify"
)

// oncePerMinute is for an email that a person asks for: a double click is one request, but who asks
// again after a minute has got nothing and wants another email. That one replaces a job that still
// waits for a retry.
type oncePerMinute struct{}

func (oncePerMinute) DedupWindow() time.Duration { return time.Minute }

// VerifyEmail sends the link that confirms the address of the user.
type VerifyEmail struct {
	oncePerMinute
	UserID string `json:"user_id"`
}

func (p VerifyEmail) DedupKey() string { return p.UserID }

// PasswordReset sends the link for a new password if a user has the address.
type PasswordReset struct {
	oncePerMinute
	Email string `json:"email"`
}

// DedupKey is the address as the database compares it: only ASCII letters have no case. So nobody
// gets two emails for two spellings, and nobody blocks the address of another person.
func (p PasswordReset) DedupKey() string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, p.Email)
}

// ChangeEmail sends the link that confirms a change of the address, to the new one. A request for
// another address has another id, so it does not wait for the end of the minute.
type ChangeEmail struct {
	oncePerMinute
	RequestID string `json:"request_id"`
}

func (p ChangeEmail) DedupKey() string { return p.RequestID }

// EmailChanged tells the old address about the change. Only the payload still knows the address.
type EmailChanged struct {
	Email  string `json:"email"`
	Locale string `json:"locale"`
}

// Invite sends the link of an invitation to an organization.
type Invite struct {
	oncePerMinute
	InvitationID string `json:"invitation_id"`
}

func (p Invite) DedupKey() string { return p.InvitationID }

// Mail sends an email about a document to a signer. Template is one of mail.Names.
type Mail struct {
	oncePerMinute
	OrgID    string `json:"org_id"`
	Template string `json:"template"`
	SignerID string `json:"signer_id"`
	// NewAddressAt is set when the signer has just entered another address: that email is no
	// repetition of the one before.
	NewAddressAt time.Time `json:"new_address_at,omitzero"`
}

func (p Mail) DedupKey() string {
	key := p.Template + ":" + p.SignerID
	if !p.NewAddressAt.IsZero() {
		key += ":" + strconv.FormatInt(p.NewAddressAt.UnixMicro(), 10)
	}
	return key
}

// SMS tells a signer that the document is finished, which happens once.
type SMS struct {
	OrgID    string `json:"org_id"`
	SignerID string `json:"signer_id"`
}

func (p SMS) DedupKey() string { return p.SignerID }

// WebhookEvent tells the webhooks of the organization what happened. Its job makes one
// WebhookDelivery for each of them, so that a broken receiver neither delays nor repeats the others.
type WebhookEvent struct {
	EventID    string         `json:"event_id"`
	OrgID      string         `json:"org_id"`
	Type       string         `json:"type"`
	OccurredAt time.Time      `json:"occurred_at"`
	Data       map[string]any `json:"data"` // goes to the receivers as it is
}

// EnqueueWebhookEvent adds an event that happens now. Call it in the transaction of the change.
func EnqueueWebhookEvent(ctx context.Context, q Querier, orgID, eventType string, data map[string]any) error {
	return Enqueue(ctx, q, KindWebhookEvent, WebhookEvent{
		EventID: uuid.NewV4().String(), OrgID: orgID, Type: eventType, OccurredAt: time.Now(), Data: data,
	}, time.Time{})
}

// WebhookDelivery sends an event to one webhook. Body is a string because the database changes the
// order of keys in JSON, and every attempt must send the same bytes.
type WebhookDelivery struct {
	OrgID     string `json:"org_id"`
	WebhookID string `json:"webhook_id"`
	EventID   string `json:"event_id"`
	Body      string `json:"body"`
}

func (p WebhookDelivery) DedupKey() string { return p.EventID + ":" + p.WebhookID }

// DocumentExpire closes a document when its deadline comes. It has no DedupKey: a deadline that moves
// needs a second job.
type DocumentExpire struct {
	DocumentID string `json:"document_id"`
}

// SigningNotify sends a message about a document to a signer, or to the author if SignerID is empty.
// Template is one of mail.Names, or sms. The link is not here: it lets people in.
type SigningNotify struct {
	DocumentID string `json:"document_id"`
	SignerID   string `json:"signer_id"`
	Template   string `json:"template"`
}
