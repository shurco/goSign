package signing

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"uuid"

	"github.com/shurco/gosign/internal/jobs"
)

// runExpiry moves the clock and runs the jobs for the deadlines that are due.
func (d *desk) runExpiry(now time.Time) {
	d.t.Helper()

	d.now = now
	jobs.Register(jobs.KindDocumentExpire, func(ctx context.Context, job jobs.Job) error {
		var p jobs.DocumentExpire
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			return err
		}
		return d.service.Expire(ctx, p.DocumentID)
	})
	jobs.RunDue(d.t.Context(), d.pool, now)
}

// sentUntil is a document for these signers with a deadline.
func (d *desk) sentUntil(deadline time.Time, roles ...string) *Document {
	d.t.Helper()

	in := d.input(roles...)
	in.ExpiresAt = &deadline
	return d.send(d.create(in).ID)
}

func (d *desk) wantStatus(docID, want string) {
	d.t.Helper()

	if got := d.load(docID).Status; got != want {
		d.t.Errorf("document = %q, want %q", got, want)
	}
}

func TestExpire(t *testing.T) {
	d := newDesk(t, "ann")
	deadline := d.now.Add(time.Hour)
	doc, endless := d.sentUntil(deadline, "ann"), d.sent("ann")

	d.runExpiry(deadline.Add(-time.Second))
	d.wantStatus(doc.ID, DocumentSent)
	d.runExpiry(deadline)
	d.wantStatus(doc.ID, DocumentExpired)
	d.wantStatus(endless.ID, DocumentSent)

	if got := d.text(`SELECT (finished_at = $2)::text FROM document WHERE id = $1`, doc.ID, deadline); got != "true" {
		t.Error("the time of the end is not the one of the job")
	}
	if got := d.text(`SELECT body->'actor'->>'kind' FROM document_event WHERE document_id = $1 AND type = 'document.expired'`, doc.ID); got != actorSystem {
		t.Errorf("actor = %q", got)
	}
	d.wantEvents(doc.ID, "document.created document.sent signer.invited document.expired")
	d.wantIntact(doc.ID)

	ok(t, d.service.Expire(t.Context(), doc.ID)) // a job can run twice
	d.wantEvents(doc.ID, "document.created document.sent signer.invited document.expired")
}

func TestExpire_Extended(t *testing.T) {
	d := newDesk(t, "ann")
	deadline := d.now.Add(time.Hour)
	doc := d.sentUntil(deadline, "ann")
	later := deadline.Add(time.Hour)
	d.exec(`UPDATE document SET expires_at = $2 WHERE id = $1`, doc.ID, later)
	ok(t, jobs.Enqueue(t.Context(), d.pool, jobs.KindDocumentExpire, jobs.DocumentExpire{DocumentID: doc.ID}, later))

	d.runExpiry(deadline)
	d.wantStatus(doc.ID, DocumentSent)
	d.wantEvents(doc.ID, "document.created document.sent signer.invited")
	d.runExpiry(later)
	d.wantStatus(doc.ID, DocumentExpired)
	d.wantIntact(doc.ID)
}

// The clock was set back a moment after the job was taken.
func TestExpire_TooEarly(t *testing.T) {
	d := newDesk(t, "ann")
	deadline := d.now.Add(time.Hour)
	doc := d.sentUntil(deadline, "ann")

	d.runExpiry(deadline.Add(-time.Second)) // the job is not due yet
	jobs.RunDue(t.Context(), d.pool, deadline)
	d.wantStatus(doc.ID, DocumentSent)
	d.runExpiry(deadline.Add(time.Minute)) // the second attempt
	d.wantStatus(doc.ID, DocumentExpired)
}

func TestExpire_NothingToDo(t *testing.T) {
	d := newDesk(t, "ann")
	draft, endless := d.create(d.input("ann")), d.sent("ann")

	for _, doc := range []*Document{draft, endless} {
		before := d.rows(doc.ID)
		ok(t, d.service.Expire(t.Context(), doc.ID))
		if d.rows(doc.ID) != before {
			t.Errorf("a document that is %s without a deadline has changed", doc.Status)
		}
	}
	ok(t, d.service.Expire(t.Context(), uuid.NewV4().String()))
	ok(t, d.service.Expire(t.Context(), "no-uuid"))
	if got := d.text(`SELECT count(*)::text FROM job WHERE kind = $1`, jobs.KindDocumentExpire); got != "0" {
		t.Errorf("%s jobs for a deadline, want none", got)
	}
}
