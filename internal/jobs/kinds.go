package jobs

import (
	"fmt"
	"strings"
	"time"
)

// The kinds of jobs and what is in their payloads. A payload names people and documents by id: the
// handler reads the rest when it runs, also the secret address of a signing link.
const (
	KindVerifyEmail     = "auth.verify_email"
	KindPasswordReset   = "auth.password_reset"
	KindChangeEmail     = "auth.change_email"
	KindEmailChanged    = "auth.email_changed"
	KindSecurityNotice  = "auth.security_notice"
	KindInvite          = "org.invite"
	KindWebhookEvent    = "webhook.event"
	KindWebhookDeliver  = "webhook.deliver"
	KindWebhookDisabled = "webhook.disabled"
	KindDocumentExpire  = "document.expire"
	KindSignerRemind    = "signer.remind"
	KindSigningNotify   = "signing.notify"
	KindDocumentSeal    = "document.seal"
	KindExportBuild     = "export.build"
	KindExportReady     = "export.ready"
	KindBatchRow        = "batch.row"
)

// slowKinds are how many jobs of a kind one worker runs at a time. The receivers of webhooks can take
// their time with every answer, and two large documents have no room in the memory of a worker together. A job over the limit waits in the queue, where it loses neither
// time nor an attempt. All of them leave room for the emails.
//
// ponytail: one limit for all webhooks, so many events for a dead receiver still delay the webhooks of
// others and the finished files. A limit for each webhook if that happens.
var slowKinds = map[string]int{KindWebhookDeliver: 2, KindDocumentSeal: 1}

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

// SecurityNotice tells the user about a change of how they sign in. Template is one of the notices of
// internal/mail, such as two_factor_on.
type SecurityNotice struct {
	UserID   string `json:"user_id"`
	Template string `json:"template"`
}

// WrongCodes is the notice that somebody with the password of the user is guessing the code: one
// email a day at most.
type WrongCodes struct{ SecurityNotice }

func (p WrongCodes) DedupKey() string { return p.UserID }

func (WrongCodes) DedupWindow() time.Duration { return 24 * time.Hour }

// Invite sends the link of an invitation to an organization.
type Invite struct {
	oncePerMinute
	InvitationID string `json:"invitation_id"`
}

func (p Invite) DedupKey() string { return p.InvitationID }

// WebhookEvent tells the webhooks of the organization what happened. Its job makes one
// WebhookDelivery for each of them, so that a broken receiver neither delays nor repeats the others.
type WebhookEvent struct {
	EventID    string         `json:"event_id"`
	OrgID      string         `json:"org_id"`
	Type       string         `json:"type"`
	Seq        int            `json:"seq"` // in the journal of the document
	OccurredAt time.Time      `json:"occurred_at"`
	Data       map[string]any `json:"data"` // goes to the receivers as it is
}

// WebhookDelivery is one try to send an event to one webhook. The delivery holds the body and counts
// the tries, so a job that runs again after its try is saved does nothing.
type WebhookDelivery struct {
	OrgID      string `json:"org_id"`
	DeliveryID string `json:"delivery_id"`
	Try        int    `json:"try"` // 1 for the first one
	// Manual is a send that a person has asked for while the delivery waits. It is not a try of the
	// schedule: if it fails, the delivery waits as before.
	Manual bool `json:"manual,omitempty"`
}

// WebhookDisabled tells an owner or administrator that the server has switched a webhook off. Each
// has a job of their own, so that a repetition reaches nobody twice.
type WebhookDisabled struct {
	OrgID     string `json:"org_id"`
	WebhookID string `json:"webhook_id"`
	UserID    string `json:"user_id"`
}

// DocumentExpire closes a document when its deadline comes. It has no DedupKey: a deadline that moves
// needs a second job.
type DocumentExpire struct {
	DocumentID string `json:"document_id"`
}

// SignerRemind reminds a signer who has not signed, at the time that the job was planned for.
type SignerRemind struct {
	DocumentID string    `json:"document_id"`
	SignerID   string    `json:"signer_id"`
	InvitedAt  time.Time `json:"invited_at"`        // of the invitation that the reminder belongs to
	Days       int       `json:"days,omitzero"`     // after the invitation, 0 for the reminder before the deadline
	Deadline   time.Time `json:"deadline,omitzero"` // of that reminder: a moved deadline has another job
}

// DedupKey keeps a change of a document from planning a reminder twice.
func (p SignerRemind) DedupKey() string {
	return fmt.Sprintf("%s:%d:%d:%d", p.SignerID, p.InvitedAt.UnixMicro(), p.Days, p.Deadline.UnixMicro())
}

// DocumentSeal makes the finished file of a completed document. It has no DedupKey: who asks again after
// the last attempt has failed needs a new job.
type DocumentSeal struct {
	DocumentID string `json:"document_id"`
}

// SigningNotify sends a message about a document to a signer, or to the author if SignerID is empty.
// Template is one of mail.Names, or sms. The link is not here: it lets people in.
type SigningNotify struct {
	DocumentID string `json:"document_id"`
	SignerID   string `json:"signer_id"`
	Template   string `json:"template"`
	Event      int    `json:"event"` // the number in the journal of the event that asks for the message
}

// Export names an export of an organization: to build its archive, or to tell that it is ready.
type Export struct {
	OrgID    string `json:"org_id"`
	ExportID string `json:"export_id"`
}

// BatchRow makes and sends the document of one row of a bulk send. The row itself tells whether that has
// happened already.
type BatchRow struct {
	OrgID   string `json:"org_id"`
	BatchID string `json:"batch_id"`
	Row     int    `json:"row"`
}
