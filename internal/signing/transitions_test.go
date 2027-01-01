package signing

import (
	"testing"
	"time"

	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Every action in every state. The answer is an error code, or the states of the document and of
// the signer afterwards.
func TestTransitions_Table(t *testing.T) {
	const (
		notSent, sent, done, declined = webutil.CodeNotSent, webutil.CodeAlreadySent, webutil.CodeCompleted, webutil.CodeDeclined
		expired, voided, turn         = webutil.CodeExpired, webutil.CodeVoided, webutil.CodeNotYourTurn
		signed, unknown               = webutil.CodeAlreadySigned, webutil.CodeNotFound
	)
	statusOf := map[string]int{
		notSent: 409, sent: 409, done: 409, declined: 409, expired: 410, voided: 410, turn: 409, signed: 409, unknown: 404,
	}

	d := newDesk(t, "ann", "bob")
	d.useMail(25)
	start := d.now
	deadline := start.Add(time.Hour)
	input := func(positions ...int) CreateInput {
		in := d.mailInput("ann", "bob")
		in.ExpiresAt = &deadline
		for i, position := range positions {
			in.Signers[i].Position = position
		}
		return in
	}
	inOrder := func() *Document { return d.send(d.create(input()).ID) }
	together := func() *Document { return d.send(d.create(input(1, 1)).ID) }
	then := func(doc *Document, err error) *Document { d.t.Helper(); ok(d.t, err); return doc }

	actions := []struct {
		name string
		do   func(doc *Document, role string) error
	}{
		{"UpdateDraft", func(doc *Document, _ string) error {
			_, err := d.service.UpdateDraft(t.Context(), user1, d.load(doc.ID), input())
			return err
		}},
		{"Send", func(doc *Document, _ string) error { return d.service.Send(t.Context(), user1, doc.ID, Meta{}) }},
		{"Void", func(doc *Document, _ string) error {
			return d.service.Void(t.Context(), user1, doc.ID, "reason", Meta{})
		}},
		{"Expire", func(doc *Document, _ string) error { return d.service.Expire(t.Context(), doc.ID) }},
		{"Remind", func(doc *Document, role string) error {
			return d.service.Remind(t.Context(), user1, doc.ID, []string{d.signer(doc, role).ID}, Meta{})
		}},
		{"UpdateSigner", func(doc *Document, role string) error {
			return d.service.UpdateSigner(t.Context(), user1, d.signer(doc, role).ID, "Eve", "eve@example.com", "", Meta{})
		}},
		{"Open", func(doc *Document, role string) error {
			return d.service.Open(t.Context(), d.token(doc, role), Meta{})
		}},
		{"SaveDraft", func(doc *Document, role string) error {
			return d.service.SaveDraft(t.Context(), d.token(doc, role), map[string]any{"field-ann": "A"})
		}},
		{"Identify", func(doc *Document, role string) error {
			return d.service.Identify(t.Context(), d.token(doc, role), "Signer "+role, role+"@example.com", Meta{})
		}},
		{"Complete", func(doc *Document, role string) error { return d.complete(doc, role, "Another name") }},
		{"Decline", func(doc *Document, role string) error { return d.decline(doc, role) }},
	}

	for _, state := range []struct {
		name string
		role string
		make func() *Document
		want [11]string // in the order of the actions
	}{
		{"draft", "ann", func() *Document { return d.create(input()) }, [11]string{
			"draft waiting", "sent invited", "voided waiting", "draft waiting", notSent, notSent,
			unknown, unknown, unknown, unknown, unknown,
		}},
		{"waiting", "bob", inOrder, [11]string{
			sent, sent, "voided waiting", "sent waiting", turn, "sent waiting",
			turn, turn, turn, turn, turn,
		}},
		{"invited", "ann", inOrder, [11]string{
			sent, sent, "voided invited", "sent invited", "sent invited", "sent invited",
			"sent opened", "sent invited", "sent invited", "sent signed", "declined declined",
		}},
		{"opened", "ann", func() *Document {
			doc := inOrder()
			return then(doc, d.service.Open(t.Context(), d.token(doc, "ann"), Meta{}))
		}, [11]string{
			sent, sent, "voided opened", "sent opened", "sent opened", "sent invited",
			"sent opened", "sent opened", "sent opened", "sent signed", "declined declined",
		}},
		{"the last one", "bob", func() *Document {
			doc := inOrder()
			return then(doc, d.complete(doc, "ann", "Ann"))
		}, [11]string{
			sent, sent, "voided invited", "sent invited", "sent invited", "sent invited",
			"sent opened", "sent invited", "sent invited", "completed signed", "declined declined",
		}},
		{"signed", "ann", func() *Document {
			doc := inOrder()
			return then(doc, d.complete(doc, "ann", "Ann"))
		}, [11]string{
			sent, sent, "voided signed", "sent signed", signed, signed,
			signed, signed, signed, signed, signed,
		}},
		{"completed", "ann", func() *Document {
			doc := inOrder()
			then(doc, d.complete(doc, "ann", "Ann"))
			return then(doc, d.complete(doc, "bob", "Bob"))
		}, [11]string{
			done, done, done, "completed signed", done, done,
			done, done, done, signed, done,
		}},
		{"declined", "ann", func() *Document {
			doc := together()
			return then(doc, d.decline(doc, "bob"))
		}, [11]string{
			declined, declined, declined, "declined invited", declined, declined,
			declined, declined, declined, declined, declined,
		}},
		{"voided", "ann", func() *Document {
			doc := inOrder()
			return then(doc, d.service.Void(t.Context(), user1, doc.ID, "reason", Meta{}))
		}, [11]string{
			voided, voided, voided, "voided invited", voided, voided,
			voided, voided, voided, voided, voided,
		}},
		{"expired", "ann", func() *Document {
			doc := inOrder()
			d.now = deadline
			return then(doc, d.service.Expire(t.Context(), doc.ID))
		}, [11]string{
			expired, expired, expired, "expired invited", expired, expired,
			expired, expired, expired, expired, expired,
		}},
	} {
		for i, action := range actions {
			t.Run(state.name+" "+action.name, func(t *testing.T) {
				d.t, d.now = t, start
				doc := state.make()
				if d.now.Equal(start) {
					d.now = start.Add(remindPause)
				}
				before, want := d.rows(doc.ID), state.want[i]

				err := action.do(doc, state.role)
				if status, refused := statusOf[want]; refused {
					wantRefusal(t, err, status, want)
					if d.rows(doc.ID) != before {
						t.Error("the refusal has changed something")
					}
				} else {
					ok(t, err)
					after := d.load(doc.ID)
					if got := after.Status + " " + d.signer(after, state.role).Status; got != want {
						t.Errorf("states = %q, want %q", got, want)
					}
				}
				d.wantIntact(doc.ID)
			})
		}
	}
}

// Nobody has stored the end yet. The first action after the deadline does it, and is refused.
func TestTransitions_Overdue(t *testing.T) {
	d := newDesk(t, "ann")
	d.useMail(25)
	deadline := d.now.Add(time.Hour)

	for name, do := range map[string]func(doc *Document) error{
		"Void":   func(doc *Document) error { return d.service.Void(t.Context(), user1, doc.ID, "reason", Meta{}) },
		"Remind": func(doc *Document) error { return d.service.Remind(t.Context(), user1, doc.ID, nil, Meta{}) },
		"UpdateSigner": func(doc *Document) error {
			return d.service.UpdateSigner(t.Context(), user1, doc.Signers[0].ID, "Eve", "eve@example.com", "", Meta{})
		},
		"Open":      func(doc *Document) error { return d.service.Open(t.Context(), d.token(doc, "ann"), Meta{}) },
		"SaveDraft": func(doc *Document) error { return d.service.SaveDraft(t.Context(), d.token(doc, "ann"), nil) },
		"Identify": func(doc *Document) error {
			return d.service.Identify(t.Context(), d.token(doc, "ann"), "Ann", "ann@example.com", Meta{})
		},
		"Complete": func(doc *Document) error { return d.complete(doc, "ann", "Ann") },
		"Decline":  func(doc *Document) error { return d.decline(doc, "ann") },
	} {
		d.now = deadline.Add(-time.Hour)
		doc := d.sentUntil(deadline, "ann")
		d.now = deadline
		if err := do(doc); err == nil || err.Error() != errExpired.Error() {
			t.Errorf("%s: error = %v, want that the deadline has passed", name, err)
		}
		if got := d.events(doc.ID); got != "document.created document.sent signer.invited document.expired" {
			t.Errorf("%s: events = %q", name, got)
		}
		d.wantStatus(doc.ID, DocumentExpired)
		d.wantIntact(doc.ID)
	}
}

func TestCheckState(t *testing.T) {
	for status, want := range map[string]struct {
		status int
		code   string
	}{
		DocumentDraft:     {409, webutil.CodeNotSent},
		DocumentSent:      {409, webutil.CodeAlreadySent},
		DocumentCompleted: {409, webutil.CodeCompleted},
		DocumentDeclined:  {409, webutil.CodeDeclined},
		DocumentExpired:   {410, webutil.CodeExpired},
		DocumentVoided:    {410, webutil.CodeVoided},
	} {
		wantRefusal(t, checkState(status), want.status, want.code)
		if err := checkState(status, status); err != nil {
			t.Errorf("%s: %v, want no error", status, err)
		}
	}
	if checkState("unknown", DocumentSent) == nil {
		t.Error("an unknown state allows everything")
	}
}
