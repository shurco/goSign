package signing

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/testutil"
)

func TestWebhook_Events(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	ann := d.signer(doc, "ann").ID
	d.link(ann)
	ok(t, d.service.UpdateSigner(t.Context(), user1, ann, "Ann", "ann@example.com", "", Meta{}))
	doc = d.load(doc.ID)
	ok(t, d.complete(doc, "ann", "Ann"))
	ok(t, d.complete(doc, "bob", "Bob"))

	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.link_issued signer.changed signer.invited "+
		"signer.opened signer.signed signer.invited signer.opened signer.signed document.completed")
	d.wantWebhooks(doc.ID, "document.created:1 document.sent:2 signer.opened:7 signer.signed:8 signer.opened:10 signer.signed:11 document.completed:12")

	var event jobs.WebhookEvent
	ok(t, json.Unmarshal([]byte(d.text(`SELECT payload::text FROM job WHERE kind = $1 AND payload->>'event_id' = $2`, jobs.KindWebhookEvent, doc.ID+":8")), &event))
	if event.OrgID != user1.OrgID || !event.OccurredAt.Equal(d.now) ||
		len(event.Data) != 5 || event.Data["external_id"] != "" || event.Data["metadata"] != nil || event.Data["document_id"] != doc.ID || event.Data["signer_id"] != ann || event.Data["status"] != SignerSigned {
		t.Errorf("event = %+v, want ids, the state and the two fields of the sender", event)
	}
}

func TestWebhook_Ends(t *testing.T) {
	d := newDesk(t, "ann")
	declined, voided := d.sent("ann"), d.create(d.input("ann"))
	ok(t, d.decline(declined, "ann"))
	ok(t, d.service.Void(t.Context(), user1, voided.ID, "", Meta{}))
	deadline := d.now.Add(time.Hour)
	expired := d.sentUntil(deadline, "ann")
	d.now = deadline
	if err := d.complete(expired, "ann", "Ann"); !errors.Is(err, errExpired) { // before the job for the deadline
		t.Errorf("error = %v, want that the deadline has passed", err)
	}

	d.wantWebhooks(declined.ID, "document.created:1 document.sent:2 signer.declined:4 document.declined:5")
	d.wantWebhooks(voided.ID, "document.created:1 document.voided:2")
	d.wantWebhooks(expired.ID, "document.created:1 document.sent:2 document.expired:4")
}

func TestSeal_WebhookSealed(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.signed()
	d.seal(doc.ID)

	d.wantWebhooks(doc.ID, "document.created:1 document.sent:2 signer.opened:4 signer.signed:5 document.completed:6 document.sealed:7")
	var event jobs.WebhookEvent
	ok(t, json.Unmarshal([]byte(d.text(`SELECT payload::text FROM job WHERE kind = $1 AND payload->>'type' = 'document.sealed'`, jobs.KindWebhookEvent)), &event))
	if len(event.Data) != 4 || event.Data["document_id"] != doc.ID || event.Data["status"] != DocumentCompleted {
		t.Errorf("data = %v, want the id, the state and the two fields of the sender", event.Data)
	}
}

// Who gets the email wants to download the file.
func TestSeal_MailsAfterFile(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	in := d.input("ann")
	in.Signers[0].Email = "ann@example.com"
	doc := d.send(d.create(in).ID)
	ok(t, d.complete(doc, "ann", "Ann"))
	post.want(0)
	ok(t, d.service.SealFailed(t.Context(), doc.ID, "failed"))
	post.want(0)
	d.seal(doc.ID)
	post.want(0, "ann@example.com"+finished, testutil.User1.Email+finished)
}

// The jobs are in the transaction of the change: both are stored or none.
func TestWebhook_SameTx(t *testing.T) {
	const count = `SELECT count(*)::text FROM job`

	d := newDesk(t, "ann")
	doc := d.create(d.mailInput("ann"))
	before := d.text(count)

	rollback := errors.New("rollback")
	err := pgx.BeginFunc(t.Context(), d.pool, func(tx pgx.Tx) error {
		locked, err := lockDocument(t.Context(), tx, user1.OrgID, doc.ID)
		if err != nil {
			return err
		}
		if err := d.service.send(t.Context(), tx, user1, locked, *d.ownForm(d.page), Meta{}); err != nil {
			return err
		}
		var inside string
		if err := tx.QueryRow(t.Context(), count).Scan(&inside); err != nil {
			return err
		}
		if inside == before {
			t.Error("the change has added no jobs")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if after := d.text(count); after != before {
		t.Errorf("%s jobs after the rollback, want %s", after, before)
	}

	d.exec(`ALTER TABLE job RENAME TO job_gone`)
	if err := d.service.Void(t.Context(), user1, doc.ID, "", Meta{}); err == nil {
		t.Error("no error without the queue")
	}
	d.wantStatus(doc.ID, DocumentDraft)
	d.wantEvents(doc.ID, EventDocumentCreated)
}

// An SMS has a job of its own, so that a failure repeats no email.
func TestMessages_SMS(t *testing.T) {
	doc := &Document{ID: "doc", Signers: []Signer{{ID: "ann", Email: "ann@example.com", Phone: "+15550101"}, {ID: "bob"}}}
	event := news{Event: Event{Type: EventDocumentSealed}}

	messages, silent := doc.messages(event, channels{mail: true, sms: true})
	if len(messages) != 2 || silent != 0 ||
		messages[0] != (jobs.SigningNotify{DocumentID: "doc", SignerID: "ann", Template: templateCompleted}) ||
		messages[1] != (jobs.SigningNotify{DocumentID: "doc", SignerID: "ann", Template: templateSMS}) {
		t.Errorf("messages = %+v, %d silent, want an email and an SMS to ann", messages, silent)
	}
	if messages, silent = doc.messages(event, channels{mail: true}); len(messages) != 1 || silent != 0 {
		t.Errorf("messages = %+v, %d silent, want an email", messages, silent)
	}
}
