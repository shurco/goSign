package audit

import (
	"cmp"
	"time"
)

// All texts of the page.
const (
	textTitle      = "Page of signatures"
	textDocument   = "Document"
	textDocumentID = "Document ID"
	textFormHash   = "SHA-256 of the form"

	textEmail       = "Email"
	textRole        = "Role"
	textSent        = "Sent"
	textOpened      = "Opened"
	textSigned      = "Signed"
	textIP          = "IP address"
	textPlace       = "Place"
	textConsent     = "Consent"
	textSignatureID = "Signature ID"
	textFile        = "File"
	textUnknown     = "unknown"

	textFileHash = "SHA-256 of the file"

	textEvents = "Events"
	textNumber = "No."
	textTime   = "Time"
	textEvent  = "Event"
	textWho    = "Who"

	textCompleted   = "Completed"
	textEventNumber = "Event number"
	textEventHash   = "Hash of the event"
	textVerify      = "Check it here"

	// Community keeps this line, there is no setting for it.
	textVia = "Signed via Firmisto"
)

var eventTexts = map[string]string{
	"document.created":   "Document created",
	"document.sent":      "Document sent",
	"document.completed": "Document completed",
	"signer.invited":     "Signer invited",
	"signer.notified":    "Email to the signer sent",
	"signer.reminded":    "Signer reminded",
	"signer.changed":     "Signer changed",
	"signer.link_issued": "Link for the signer issued",
	"signer.opened":      "Document opened",
	"signer.signed":      "Document signed",

	"document.deadline_changed": "Deadline changed",
}

// eventText is the type itself if there is no text for it.
func eventText(kind string) string { return cmp.Or(eventTexts[kind], kind) }

func orUnknown(text string) string { return cmp.Or(text, textUnknown) }

func timeText(at time.Time) string {
	if at.IsZero() {
		return textUnknown
	}
	return at.UTC().Format("2006-01-02 15:04:05 UTC")
}

// hashText puts a hash of 64 characters into two lines of 32. A reader writes the second line directly behind the
// first one to get the hash.
func hashText(hash string) string {
	const half = 32
	if len(hash) <= half {
		return hash
	}
	return hash[:half] + "\n" + hash[half:]
}
