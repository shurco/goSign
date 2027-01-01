package signing

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// The answer of the server can be lost, and the page sends the same again.
func TestComplete_Repeated(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	repeat := func() {
		t.Helper()
		before := d.rows(doc.ID)
		ok(t, d.complete(doc, "ann", "Ann"))
		wantRefusal(t, d.complete(doc, "ann", "Another"), 409, webutil.CodeAlreadySigned)
		if d.rows(doc.ID) != before {
			t.Error("the repeated request has changed something")
		}
	}

	ok(t, d.complete(doc, "ann", "Ann"))
	repeat()
	ok(t, d.complete(doc, "bob", "Bob"))
	repeat() // the document is completed now
	ok(t, d.complete(doc, "bob", "Bob"))
	d.wantIntact(doc.ID)
}

func TestComplete_RepeatedAfterDecline(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	ok(t, d.complete(doc, "ann", "Ann"))
	ok(t, d.decline(doc, "bob"))

	ok(t, d.complete(doc, "ann", "Ann"))
	wantRefusal(t, d.complete(doc, "bob", "Bob"), 409, webutil.CodeDeclined)
	d.wantIntact(doc.ID)
}

func TestComplete_RepeatedAfterMidnight(t *testing.T) {
	d := newDesk(t)
	form := d.ownForm(d.page)
	date := form.Fields[0]
	date.ID, date.Type, date.ReadOnly, date.Default = "date", docform.TypeDate, true, docform.SigningDate
	form.Fields = append(form.Fields, date)
	doc := d.sentForm(form, "ann")
	complete := func() error {
		return d.service.Complete(t.Context(), d.token(doc, "ann"), CompleteInput{Values: map[string]any{"name": "Ann"}, Consent: agreed}, Meta{})
	}

	d.now = time.Date(2026, 12, 30, 23, 59, 59, 0, time.UTC)
	ok(t, complete())
	d.now = d.now.Add(time.Minute)
	ok(t, complete())
	if got := d.text(`SELECT "values"->>'date' FROM signer WHERE document_id = $1`, doc.ID); got != "2026-12-30" {
		t.Errorf("date = %q, want the one of the signature", got)
	}
}

func TestComplete_SameTwiceAtOnce(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	sign := func() error { return d.complete(doc, "ann", "Ann") }

	for _, err := range atOnce(sign, sign, sign) {
		if err != nil {
			t.Errorf("error = %v, want that the signature is there", err)
		}
	}
	if n := strings.Count(d.events(doc.ID), EventSignerSigned); n != 1 {
		t.Errorf("%d signatures in the journal, want 1", n)
	}
	d.wantIntact(doc.ID)
}

func TestComplete_VsDecline(t *testing.T) {
	d := newDesk(t, "ann")
	d.race(DocumentDeclined, func(doc *Document) error { return d.decline(doc, "ann") })
}

func TestComplete_VsVoid(t *testing.T) {
	d := newDesk(t, "ann")
	d.race(DocumentVoided, func(doc *Document) error { return d.service.Void(t.Context(), user1, doc.ID, "a mistake", Meta{}) })
}

// race lets the only signer sign while somebody closes the document. One of the two wins.
func (d *desk) race(closed string, closeDocument func(*Document) error) {
	d.t.Helper()

	for range 50 {
		doc := d.sent("ann")
		errs := atOnce(
			func() error { return d.complete(doc, "ann", "Ann") },
			func() error { return closeDocument(doc) },
		)
		want, loser := DocumentCompleted, errs[1]
		if errs[0] != nil {
			want, loser = closed, errs[0]
		}
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(loser, documentErrors[want]) {
			d.t.Fatalf("errors = %v, want one, about the state of the document", errs)
		}
		if got := d.load(doc.ID).Status; got != want {
			d.t.Errorf("document = %q, want %q", got, want)
		}
		d.wantIntact(doc.ID)
	}
}
