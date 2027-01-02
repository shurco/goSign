package signing

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/sms"
)

// Messages about a document. The first five are emails with the same name in internal/mail.
const (
	templateInvitation = "invitation"
	templateReminder   = "reminder"
	templateCompleted  = "completed"
	templateDeclined   = "declined"
	templateExpired    = "expired"
	templateSMS        = "sms" // the SMS about a completed document
)

// authorTemplates are the emails to the author. Nobody hears that a document is completed before its
// file is there.
var authorTemplates = map[string]string{
	EventDocumentSealed:   templateCompleted,
	EventDocumentDeclined: templateDeclined,
	EventDocumentExpired:  templateExpired,
}

// news is an event that other people and systems have not been told yet.
type news struct {
	Event
	actorKind string
	data      any // of the entry
}

// record writes an event to the journal and keeps it for announce.
func (d *Document) record(ctx context.Context, tx pgx.Tx, e entry) error {
	event, err := appendEvent(ctx, tx, d.OrganizationID, d.ID, e)
	d.news = append(d.news, news{event, e.Actor.Kind, e.Data})
	return err
}

// channels tells how people can be told that a document is closed.
type channels struct{ mail, sms bool }

// readChannels reads the settings, so a transaction must not be open. A channel counts as possible
// if the settings cannot be read: the worker reads them again, and nothing else would queue the
// message later.
func readChannels(ctx context.Context) channels {
	canSend := func(ready bool, err error) bool { return ready || err != nil }
	return channels{mail: canSend(mail.Ready(ctx)), sms: canSend(sms.Ready(ctx))}
}

// announce adds the jobs that tell people and webhooks about the events of a change, in its
// transaction. It counts the people who get no message about the end because nothing can send it.
func announce(ctx context.Context, tx pgx.Tx, doc *Document, can channels) (skipped int, err error) {
	for _, n := range doc.news {
		if slices.Contains(WebhookEvents, n.Type) {
			if err := jobs.Enqueue(ctx, tx, jobs.KindWebhookEvent, webhookEvent(doc, n.Event), time.Time{}); err != nil {
				return 0, err
			}
		}
		if n.Type == EventSignerInvited {
			if err := scheduleReminders(ctx, tx, doc, n.SignerID, n.At, n.At); err != nil {
				return 0, err
			}
		}
		messages, silent := doc.messages(n, can)
		for _, message := range messages {
			if err := jobs.Enqueue(ctx, tx, jobs.KindSigningNotify, message, time.Time{}); err != nil {
				return 0, err
			}
		}
		skipped += silent
	}
	doc.news = nil
	return skipped, nil
}

// webhookEvent has only ids, the new state, of the document or of the signer, and what the sender has put
// on the document for their own systems: the data in the journal has names, addresses and reasons.
func webhookEvent(doc *Document, event Event) jobs.WebhookEvent {
	status := cmp.Or(effects[event.Type].to, DocumentCompleted) // only document.sealed has none of its own
	data := map[string]any{"document_id": event.DocumentID, "status": status, "external_id": doc.ExternalID, "metadata": doc.Metadata}
	if event.SignerID != "" {
		data["signer_id"], data["status"] = event.SignerID, effects[event.Type].signerTo
	}
	return jobs.WebhookEvent{
		EventID: fmt.Sprintf("%s:%d", event.DocumentID, event.Seq), OrgID: doc.OrganizationID, Type: event.Type, Seq: event.Seq, OccurredAt: event.At, Data: data,
	}
}

// messages are the ones that an event needs, and how many people get none.
func (d *Document) messages(n news, can channels) (messages []jobs.SigningNotify, silent int) {
	add := func(template, signerID string) {
		messages = append(messages, jobs.SigningNotify{DocumentID: d.ID, SignerID: signerID, Template: template, Event: n.Seq})
	}

	switch n.Type {
	case EventSignerInvited:
		if d.signer(n.SignerID).Delivery == deliveryEmail { // also if nothing can send it now: nobody asks later
			add(templateInvitation, n.SignerID)
		}
	case EventSignerChanged:
		// Who came by a link and has just typed another address. After a change by the sender comes signer.invited.
		change, _ := n.data.(changedData)
		if n.actorKind == actorSigner && change.New.Email != change.Old.Email && (can.mail || d.signer(n.SignerID).Delivery == deliveryEmail) {
			add(templateInvitation, n.SignerID)
		}
	case EventSignerReminded:
		add(templateReminder, n.SignerID)
	case EventDocumentSealed:
		for _, signer := range d.Signers {
			hasEmail, hasPhone := signer.Email != "", signer.Phone != ""
			if hasEmail && can.mail {
				add(templateCompleted, signer.ID)
			}
			if hasPhone && can.sms {
				add(templateSMS, signer.ID)
			}
			if (hasEmail || hasPhone) && !(hasEmail && can.mail) && !(hasPhone && can.sms) {
				silent++
			}
		}
	}

	if template, found := authorTemplates[n.Type]; found && d.CreatedBy != "" {
		if can.mail {
			add(template, "")
		} else {
			silent++
		}
	}
	return messages, silent
}
