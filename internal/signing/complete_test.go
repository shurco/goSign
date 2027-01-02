package signing

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func TestComplete_Stored(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")

	ok(t, d.service.Complete(t.Context(), d.token(doc, "ann"), CompleteInput{
		Values:  map[string]any{"field-ann": "Ann <1>", "field-bob": "not hers", "other": "unknown"},
		Consent: Consent{Version: agreed.Version, Locale: "de"},
	}, Meta{IP: "192.0.2.7", UserAgent: "browser", Location: "Riga"}))

	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.opened signer.signed signer.invited")
	if got, want := d.text(`SELECT "values"::text FROM signer WHERE document_id = $1 AND role_id = 'ann'`, doc.ID), `{"field-ann":"Ann \u003c1\u003e"}`; got != want {
		t.Errorf("answers = %s, want %s", got, want)
	}
	if got := d.text(`SELECT concat_ws(' ', status, ip, user_agent, location, opened_at = $2, signed_at = $2) FROM signer WHERE document_id = $1 AND role_id = 'ann'`, doc.ID, d.now); got != "signed 192.0.2.7 browser Riga t t" {
		t.Errorf("signer = %q", got)
	}

	want := acceptedConsent{Version: agreed.Version, Locale: "de", TextSHA256: hexSum(consents[0].Texts["de"]), At: d.now}
	var column acceptedConsent
	ok(t, json.Unmarshal([]byte(d.text(`SELECT consent::text FROM signer WHERE document_id = $1 AND role_id = 'ann'`, doc.ID)), &column))
	var data signedData
	ok(t, json.Unmarshal([]byte(d.text(`SELECT body->>'data' FROM document_event WHERE document_id = $1 AND type = 'signer.signed'`, doc.ID)), &data))
	if column != want || data.Consent != want {
		t.Errorf("consent = %+v, in the journal %+v, want %+v", column, data.Consent, want)
	}
	d.wantIntact(doc.ID)
}

func TestComplete_OutOfOrder(t *testing.T) {
	d := newDesk(t, "ann", "bob", "eve")
	doc := d.sent("ann", "bob", "eve")

	before := d.rows(doc.ID)
	wantRefusal(t, d.complete(doc, "eve", "Eve"), 409, webutil.CodeNotYourTurn)
	if d.rows(doc.ID) != before {
		t.Error("the refusal has changed something")
	}

	ok(t, d.complete(doc, "ann", "Ann"))
	wantRefusal(t, d.complete(doc, "eve", "Eve"), 409, webutil.CodeNotYourTurn)
	ok(t, d.complete(doc, "bob", "Bob"))
	ok(t, d.complete(doc, "eve", "Eve"))
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.opened signer.signed "+
		"signer.invited signer.opened signer.signed signer.invited signer.opened signer.signed document.completed")
	if got := d.text(`SELECT concat_ws(' ', status, finished_at = $2) FROM document WHERE id = $1`, doc.ID, d.now); got != "completed t" {
		t.Errorf("document = %q", got)
	}
	d.wantIntact(doc.ID)
}

func TestComplete_ParallelLast(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	for range 10 {
		doc := d.sentTogether("ann", "bob")
		errs := atOnce(
			func() error { return d.complete(doc, "ann", "Ann") },
			func() error { return d.complete(doc, "bob", "Bob") },
		)
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("errors = %v", errs)
		}
		if got := d.load(doc.ID).Status; got != DocumentCompleted {
			t.Errorf("document = %q", got)
		}
		if n := strings.Count(d.events(doc.ID), EventDocumentCompleted); n != 1 {
			t.Errorf("%d events of the completion, want 1", n)
		}
		d.wantIntact(doc.ID)
	}
}

// atOnce runs the calls at the same time and returns their errors.
func atOnce(calls ...func() error) []error {
	errs := make([]error, len(calls))
	var running sync.WaitGroup
	for i, call := range calls {
		running.Go(func() { errs[i] = call() })
	}
	running.Wait()
	return errs
}

func TestComplete_AfterDeadline(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	deadline := d.now.Add(time.Hour)
	in := d.input("ann", "bob")
	in.ExpiresAt = &deadline
	doc := d.send(d.create(in).ID)
	d.now = deadline.Add(-time.Second)
	ok(t, d.complete(doc, "ann", "Ann"))

	d.now = deadline
	wantRefusal(t, d.complete(doc, "bob", "Bob"), 410, webutil.CodeExpired)
	wantRefusal(t, d.complete(doc, "bob", "Bob"), 410, webutil.CodeExpired)
	wantRefusal(t, d.service.Open(t.Context(), d.token(doc, "bob"), Meta{}), 410, webutil.CodeExpired)

	if got := d.text(`SELECT concat_ws(' ', status, finished_at = $2) FROM document WHERE id = $1`, doc.ID, deadline); got != "expired t" {
		t.Errorf("document = %q", got)
	}
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.opened signer.signed signer.invited document.expired")
	if got := d.load(doc.ID).Signers[1].Status; got != SignerInvited {
		t.Errorf("signer = %q, want the state before", got)
	}
	d.wantIntact(doc.ID)
}

func TestComplete_NoConsent(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	d.wantNoConsent(doc, Consent{})
}

func TestComplete_UnknownConsentVersion(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	d.wantNoConsent(doc, Consent{Version: "unknown", Locale: "en"})
	d.wantNoConsent(doc, Consent{Version: agreed.Version, Locale: "zh"}) // nobody has shown this text
	d.wantNoConsent(doc, Consent{Version: agreed.Version})
}

func (d *desk) wantNoConsent(doc *Document, consent Consent) {
	d.t.Helper()

	before := d.rows(doc.ID)
	err := d.service.Complete(d.t.Context(), d.token(doc, "ann"), CompleteInput{Values: map[string]any{"field-ann": "Ann"}, Consent: consent}, Meta{})
	wantRefusal(d.t, err, 422, webutil.CodeConsentRequired)
	if d.rows(doc.ID) != before {
		d.t.Error("the refusal has changed something")
	}
}

func TestComplete_NoName(t *testing.T) {
	d := newDesk(t, "ann")
	in := d.input("ann")
	in.Signers[0].Name = " "
	doc := d.send(d.create(in).ID)
	before := d.rows(doc.ID)

	wantRefusal(t, d.complete(doc, "ann", "Ann"), 422, webutil.CodeNameRequired)
	if d.rows(doc.ID) != before {
		t.Error("the refusal has changed something")
	}

	ok(t, d.service.Identify(t.Context(), d.token(doc, "ann"), "Ann Lee", "ann@example.com", Meta{}))
	ok(t, d.complete(doc, "ann", "Ann"))
	if got := d.text(`SELECT body->'actor'->>'name' FROM document_event WHERE document_id = $1 AND type = 'signer.signed'`, doc.ID); got != "Ann Lee" {
		t.Errorf("the journal says that %q has signed", got)
	}
	d.wantIntact(doc.ID)
}

func TestComplete_RequiredEmpty(t *testing.T) {
	d := newDesk(t)
	form := d.ownForm(d.page)
	form.Fields[0].Required = true
	doc := d.sentForm(form, "ann")
	before := d.rows(doc.ID)

	for _, values := range []map[string]any{nil, {"name": " "}} {
		err := d.service.Complete(t.Context(), d.token(doc, "ann"), CompleteInput{Values: values, Consent: agreed}, Meta{})
		if fields := wantRefusal(t, err, 422, webutil.CodeFieldsInvalid); len(fields) != 1 || fields["name"] == "" {
			t.Errorf("fields = %v, want a text for the field", fields)
		}
	}
	if d.rows(doc.ID) != before {
		t.Error("the refusal has changed something")
	}
}

// A field of the second signer is required because of the answer of the first one.
func TestComplete_EarlierAnswers(t *testing.T) {
	d := newDesk(t)
	form := d.ownForm(d.page)
	form.Roles = append(form.Roles, docform.Role{ID: "bob", Name: "Bob"})
	reason := form.Fields[0]
	reason.ID, reason.RoleID = "reason", "bob"
	reason.Rules = []docform.Rule{{
		Action: docform.ActionRequire, Match: docform.MatchAll,
		When: []docform.Condition{{FieldID: "name", Op: docform.OpEquals, Value: "Ann"}},
	}}
	form.Fields = append(form.Fields, reason)
	doc := d.sentForm(form, "ann", "bob")

	ok(t, d.service.Complete(t.Context(), d.token(doc, "ann"), CompleteInput{Values: map[string]any{"name": "Ann"}, Consent: agreed}, Meta{}))
	// He cannot answer for her.
	err := d.service.Complete(t.Context(), d.token(doc, "bob"), CompleteInput{Values: map[string]any{"name": "Eve"}, Consent: agreed}, Meta{})
	if fields := wantRefusal(t, err, 422, webutil.CodeFieldsInvalid); fields["reason"] == "" {
		t.Errorf("fields = %v, want the reason", fields)
	}
}
