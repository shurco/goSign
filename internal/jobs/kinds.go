package jobs

import (
	"strings"
	"time"
)

// The kinds of jobs and what is in their payloads. A payload names people and documents by id: the
// handler reads the rest when it runs, also the secret address of a signing link.
const (
	KindVerifyEmail   = "auth.verify_email"
	KindPasswordReset = "auth.password_reset"
	KindInvite        = "org.invite"
	KindMail          = "mail.send"
	KindSMS           = "sms.send"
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
}

func (p Mail) DedupKey() string { return p.Template + ":" + p.SignerID }

// SMS tells a signer that the document is finished, which happens once.
type SMS struct {
	OrgID    string `json:"org_id"`
	SignerID string `json:"signer_id"`
}

func (p SMS) DedupKey() string { return p.SignerID }
