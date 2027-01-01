package signing

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func TestVoid(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	void := func(reason string) error {
		return d.service.Void(t.Context(), user1, doc.ID, reason, Meta{IP: "192.0.2.1"})
	}

	wantRefusal(t, void(" "), 400, webutil.CodeValidationFailed)
	wantRefusal(t, d.service.Void(t.Context(), user2, doc.ID, "reason", Meta{}), 404, webutil.CodeNotFound)
	ok(t, void("wrong price"))
	wantRefusal(t, void("again"), 410, webutil.CodeVoided)

	if got := d.text(`SELECT concat_ws(' ', status, finished_at = $2) FROM document WHERE id = $1`, doc.ID, d.now); got != "voided t" {
		t.Errorf("document = %q", got)
	}
	if got := d.text(`SELECT concat_ws(', ', body->'actor'->>'email', body->>'ip', body->'data'->>'reason') FROM document_event WHERE document_id = $1 AND type = 'document.voided'`, doc.ID); got != testutil.User1.Email+", 192.0.2.1, wrong price" {
		t.Errorf("event = %q", got)
	}
	d.wantEvents(doc.ID, "document.created document.sent signer.invited document.voided")
	d.wantIntact(doc.ID)
}

func TestVoid_Draft(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.create(d.input("ann"))

	ok(t, d.service.Void(t.Context(), apiKey, doc.ID, "", Meta{}))
	d.wantStatus(doc.ID, DocumentVoided)
	wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 410, webutil.CodeVoided)
	d.wantIntact(doc.ID)
}

func TestVoid_Completed(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	ok(t, d.complete(doc, "ann", "Ann"))

	wantRefusal(t, d.service.Void(t.Context(), user1, doc.ID, "too late", Meta{}), 409, webutil.CodeCompleted)
	d.wantStatus(doc.ID, DocumentCompleted)
}

func TestRemind(t *testing.T) {
	d := newDesk(t, "ann", "bob", "eve")
	d.useMail(25)
	in := d.mailInput("ann", "bob", "eve")
	for i, position := range []int{1, 1, 2} {
		in.Signers[i].Position = position
	}
	doc := d.send(d.create(in).ID)
	ann, bob := doc.Signers[0].ID, doc.Signers[1].ID
	remind := func(ids ...string) { t.Helper(); ok(t, d.service.Remind(t.Context(), user1, doc.ID, ids, Meta{})) }

	d.now = d.now.Add(remindPause)
	remind(ann, ann)
	d.now = d.now.Add(remindPause)
	remind() // everybody whose turn it is
	if got := d.text(`SELECT string_agg((signer_id = $2)::text || (signer_id = $3)::text, ' ' ORDER BY seq) FROM document_event WHERE document_id = $1 AND type = 'signer.reminded'`, doc.ID, ann, bob); got != "truefalse truefalse falsetrue" {
		t.Errorf("reminded = %q, want ann, ann, bob", got)
	}
	if after := d.load(doc.ID); d.token(after, "ann") != d.token(doc, "ann") {
		t.Error("the reminder has another link")
	}
	d.wantIntact(doc.ID)
}

func TestRemind_SkipsWhoHasSigned(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	d.useMail(25)
	in := d.mailInput("ann", "bob")
	in.Signers[0].Position, in.Signers[1].Position = 1, 1
	doc := d.send(d.create(in).ID)
	ok(t, d.complete(doc, "ann", "Ann"))

	d.now = d.now.Add(remindPause)
	ok(t, d.service.Remind(t.Context(), user1, doc.ID, nil, Meta{}))
	if got := d.text(`SELECT string_agg(signer_id::text, ' ') FROM document_event WHERE document_id = $1 AND type = 'signer.reminded'`, doc.ID); got != doc.Signers[1].ID {
		t.Errorf("reminded = %q, want only bob, %s", got, doc.Signers[1].ID)
	}
}

func TestRemind_TooSoon(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	d.useMail(25)
	in := d.mailInput("ann", "bob")
	in.Signers[0].Position, in.Signers[1].Position = 1, 1
	doc := d.send(d.create(in).ID)
	ann, bob := doc.Signers[0].ID, doc.Signers[1].ID
	remind := func(ids ...string) error { return d.service.Remind(t.Context(), user1, doc.ID, ids, Meta{}) }

	d.now = d.now.Add(remindPause - time.Second) // after the invitation
	wantRefusal(t, remind(ann), 429, webutil.CodeTooSoon)
	d.now = d.now.Add(time.Second)
	ok(t, remind(bob))
	wantRefusal(t, remind(bob), 429, webutil.CodeTooSoon)
	wantRefusal(t, remind(ann, bob), 429, webutil.CodeTooSoon) // all or nobody
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.invited signer.reminded")
	d.now = d.now.Add(remindPause)
	ok(t, remind(ann, bob))

	d.now = d.now.Add(remindPause)
	ok(t, d.service.UpdateSigner(t.Context(), user1, ann, "Eve", "eve@example.com", "", Meta{})) // invites again
	wantRefusal(t, remind(ann), 429, webutil.CodeTooSoon)
	ok(t, remind(bob))
	d.wantIntact(doc.ID)
}

func TestRemind_Refused(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob") // both get a link from the sender
	ann := doc.Signers[0].ID
	other := d.sent("ann", "bob")
	for _, id := range []string{other.Signers[0].ID, "no-uuid"} {
		wantRefusal(t, d.service.Remind(t.Context(), user1, doc.ID, []string{id}, Meta{}), 404, webutil.CodeNotFound)
	}
	wantRefusal(t, d.service.Remind(t.Context(), user2, doc.ID, nil, Meta{}), 404, webutil.CodeNotFound)
	for _, ids := range [][]string{{ann}, nil} {
		wantRefusal(t, d.service.Remind(t.Context(), user1, doc.ID, ids, Meta{}), 409, webutil.CodeSignerNoEmail)
	}
	d.wantEvents(doc.ID, "document.created document.sent signer.invited")

	d.useMail(25)
	mailed := d.send(d.create(d.mailInput("ann", "bob")).ID)
	d.exec(`UPDATE setting SET value = value - 'smtp_host' WHERE key = 'smtp'`)
	d.now = d.now.Add(time.Hour)
	wantRefusal(t, d.service.Remind(t.Context(), user1, mailed.ID, nil, Meta{}), 503, webutil.CodeEmailNotConfigured)
	d.wantEvents(mailed.ID, "document.created document.sent signer.invited")
}

// The sender passes the link on to ann, which does not keep bob from getting his reminder.
func TestRemind_LeavesOutLinks(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	d.useMail(25)
	in := d.mailInput("ann", "bob")
	in.Signers[0].Delivery, in.Signers[0].Email = "link", ""
	in.Signers[0].Position, in.Signers[1].Position = 1, 1
	doc := d.send(d.create(in).ID)
	ann, bob := doc.Signers[0].ID, doc.Signers[1].ID
	remind := func(ids ...string) error { return d.service.Remind(t.Context(), user1, doc.ID, ids, Meta{}) }

	d.now = d.now.Add(remindPause)
	wantRefusal(t, remind(ann, bob), 409, webutil.CodeSignerNoEmail)
	ok(t, remind())
	ok(t, d.service.Identify(t.Context(), d.token(doc, "ann"), "Ann", "ann@example.com", Meta{})) // now she gets emails
	wantRefusal(t, remind(ann), 429, webutil.CodeTooSoon)
	d.now = d.now.Add(remindPause)
	ok(t, remind(ann))
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.invited signer.reminded signer.changed signer.reminded")
	d.wantIntact(doc.ID)
}

func TestUpdateSigner_OldLinkDead(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	old := d.token(doc, "ann")
	ok(t, d.service.Open(t.Context(), old, Meta{IP: "192.0.2.7", UserAgent: "browser", Location: "Riga"}))
	ok(t, d.service.SaveDraft(t.Context(), old, map[string]any{"field-ann": "secret"}))

	d.now = d.now.Add(time.Hour)
	ok(t, d.service.UpdateSigner(t.Context(), user1, doc.Signers[0].ID, " Eve ", "eve@example.com", "", Meta{}))

	_, err := d.service.View(t.Context(), old)
	wantRefusal(t, err, 404, webutil.CodeNotFound)
	wantRefusal(t, d.complete(doc, "ann", "Ann"), 404, webutil.CodeNotFound)

	updated := d.load(doc.ID)
	view := d.view(d.token(updated, "ann"))
	if view.Signer.Name != "Eve" || view.Signer.Email != "eve@example.com" || view.Signer.Status != SignerInvited || len(view.Draft) != 0 {
		t.Errorf("view = %+v, want Eve without the answers of before", view)
	}
	// Nothing says that Eve was invited then, or has seen the document.
	if got := d.text(`SELECT concat_ws('|', invited_at = $2, opened_at IS NULL, ip, user_agent, location) FROM signer WHERE document_id = $1`, doc.ID, d.now); got != "t|t|||" {
		t.Errorf("signer = %q, want a new invitation and nothing of the person before", got)
	}
	var data changedData
	ok(t, json.Unmarshal([]byte(d.text(`SELECT body->>'data' FROM document_event WHERE document_id = $1 AND type = 'signer.changed'`, doc.ID)), &data))
	if want := (changedData{Old: contact{Name: "Signer ann"}, New: contact{Name: "Eve", Email: "eve@example.com"}}); data != want {
		t.Errorf("data = %+v, want %+v", data, want)
	}
	ok(t, d.service.Open(t.Context(), d.token(updated, "ann"), Meta{}))
	ok(t, d.complete(updated, "ann", "Eve"))
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.opened signer.changed signer.invited "+
		"signer.opened signer.signed document.completed")
	d.wantIntact(doc.ID)
}

// The SMS about the finished document has a link that works, so it must not go to the person before.
func TestUpdateSigner_Phone(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	d.useMail(25)
	in := d.mailInput("ann", "bob")
	in.Signers[0].Phone, in.Signers[1].Phone = "+15550101", "+15550102"
	doc := d.send(d.create(in).ID)

	for i, before := range doc.Signers { // one in turn, one who waits
		for _, change := range []struct{ name, email, phone string }{
			{before.Name, before.Email, before.Phone}, // only a new link
			{before.Name, "eve@example.com", ""},
		} {
			ok(t, d.service.UpdateSigner(t.Context(), user1, before.ID, change.name, change.email, "", Meta{}))
			if got := d.load(doc.ID).Signers[i].Phone; got != change.phone {
				t.Errorf("%s, %s: phone = %q, want %q", before.RoleID, change.email, got, change.phone)
			}
		}
	}

	doc = d.load(doc.ID)
	messages, _ := doc.messages(news{Event: Event{Type: EventDocumentSealed}}, channels{mail: true, sms: true})
	if len(messages) != 3 || slices.ContainsFunc(messages, func(m jobs.SigningNotify) bool { return m.Template == templateSMS }) {
		t.Errorf("messages = %+v, want emails to the signers and the author, and no SMS", messages)
	}
	if got := d.text(`SELECT count(*)::text FROM document_event WHERE document_id = $1 AND body::text LIKE '%+1555%'`, doc.ID); got != "0" {
		t.Errorf("%s events have a phone number", got)
	}
	d.wantIntact(doc.ID)
}

// The sender can give the number of the new person, and the journal does not keep it.
func TestUpdateSigner_NewPhone(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	ann := doc.Signers[0].ID

	ok(t, d.service.UpdateSigner(t.Context(), user1, ann, "Eve", "eve@example.com", " +15550999 ", Meta{}))
	if got := d.load(doc.ID).Signers[0].Phone; got != "+15550999" {
		t.Errorf("phone = %q, want +15550999", got)
	}
	for _, phone := range []string{"+1\x00", strings.Repeat("1", maxPhone+1)} {
		wantRefusal(t, d.service.UpdateSigner(t.Context(), user1, ann, "Eve", "eve@example.com", phone, Meta{}), 400, webutil.CodeValidationFailed)
	}
	if got := d.text(`SELECT count(*)::text FROM document_event WHERE document_id = $1 AND body::text LIKE '%+1555%'`, doc.ID); got != "0" {
		t.Errorf("%s events have a phone number", got)
	}
	d.wantIntact(doc.ID)
}

func TestUpdateSigner_Waiting(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")

	ok(t, d.service.UpdateSigner(t.Context(), user1, doc.Signers[1].ID, "Eve", "eve@example.com", "", Meta{}))
	updated := d.load(doc.ID)
	if bob := updated.Signers[1]; bob.Status != SignerWaiting || bob.Email != "eve@example.com" || bob.tokenVersion != 2 {
		t.Errorf("signer = %+v, want one who waits, with a new link", bob)
	}
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.changed")
	ok(t, d.complete(updated, "ann", "Ann"))
	ok(t, d.complete(updated, "bob", "Eve"))
	d.wantIntact(doc.ID)
}

func TestUpdateSigner_Refused(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	ok(t, d.complete(doc, "ann", "Ann"))
	ann, bob, before := doc.Signers[0].ID, doc.Signers[1].ID, d.rows(doc.ID)

	wantRefusal(t, d.service.UpdateSigner(t.Context(), user1, ann, "Eve", "eve@example.com", "", Meta{}), 409, webutil.CodeAlreadySigned)
	wantRefusal(t, d.service.UpdateSigner(t.Context(), user2, bob, "Eve", "eve@example.com", "", Meta{}), 404, webutil.CodeNotFound)
	for _, typed := range [][2]string{{"", "eve@example.com"}, {"Eve", ""}, {"Eve", "no address"}, {"E\x00ve", "eve@example.com"}} {
		wantRefusal(t, d.service.UpdateSigner(t.Context(), user1, bob, typed[0], typed[1], "", Meta{}), 400, webutil.CodeValidationFailed)
	}
	if d.rows(doc.ID) != before {
		t.Error("a refusal has changed something")
	}
}
