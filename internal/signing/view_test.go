package signing

import (
	"testing"
	"time"
)

func TestView_Waiting_NoPages(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	in := d.input("ann", "bob")
	in.Title, in.Message = "Contract with Bob", "Please sign"
	doc := d.send(d.create(in).ID)
	ok(t, d.service.SaveDraft(t.Context(), d.token(doc, "ann"), map[string]any{"field-ann": "secret"}))

	view := d.view(d.token(doc, "bob"))
	if view.DocumentID != doc.ID || view.Status != DocumentSent || view.Title != "Contract with Bob" || view.Sender != "User1 Account" || view.Signer.Status != SignerWaiting {
		t.Errorf("view = %+v", view)
	}
	view.DocumentID, view.Status, view.Title, view.Sender, view.Signer.Status = "", "", "", "", ""
	if view.Signer.ID+view.Signer.Name+view.Signer.Email+view.Message != "" || view.Form != nil || view.Answers != nil || view.Draft != nil || view.Consent != nil {
		t.Errorf("view = %+v, want nothing else", view)
	}
}

func TestView_InTurn(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	in := d.input("ann", "bob")
	in.Message = "Please sign"
	doc := d.send(d.create(in).ID)
	ok(t, d.complete(doc, "ann", "Ann"))
	ok(t, d.service.SaveDraft(t.Context(), d.token(doc, "bob"), map[string]any{"field-bob": "B"}))

	view := d.view(d.token(doc, "bob"))
	if view.Signer.RoleID != "bob" || view.Signer.Name != "Signer bob" || view.Message != "Please sign" ||
		view.Form == nil || len(view.Form.Pages) != 1 || len(view.Form.Fields) != 2 {
		t.Errorf("view = %+v", view)
	}
	if len(view.Answers) != 1 || view.Answers["field-ann"] != "Ann" || len(view.Draft) != 1 || view.Draft["field-bob"] != "B" {
		t.Errorf("answers = %v, draft = %v", view.Answers, view.Draft)
	}
	if view.Consent == nil || view.Consent.Version != agreed.Version || view.Consent.Texts["en"] == "" {
		t.Errorf("consent = %+v", view.Consent)
	}
}

// Mail scanners follow the links.
func TestView_DoesNotOpen(t *testing.T) {
	d := newDesk(t, "ann")
	deadline := d.now.Add(time.Hour)
	in := d.input("ann")
	in.ExpiresAt = &deadline
	doc := d.send(d.create(in).ID)
	before := d.rows(doc.ID)

	if view := d.view(d.token(doc, "ann")); view.Signer.Status != SignerInvited || view.Form == nil {
		t.Errorf("view = %+v", view)
	}
	d.now = deadline
	if view := d.view(d.token(doc, "ann")); view.Status != DocumentExpired || view.Form != nil {
		t.Errorf("view after the deadline = %+v, want an expired document without the form", view)
	}
	if d.rows(doc.ID) != before {
		t.Error("looking at the document has changed it")
	}
}

// The link is on paper copies of old documents, so any reader can come here.
func TestView_Finished(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	ann := d.token(doc, "ann")
	ok(t, d.service.Identify(t.Context(), ann, "Ann Lee", "ann@example.com", Meta{}))
	ok(t, d.complete(doc, "ann", "Ann"))

	check := func(status string) {
		t.Helper()
		view := d.view(ann)
		if view.Status != status || view.Signer.Name != "Ann Lee" || view.Signer.Status != SignerSigned || view.Signer.SignedAt == nil || !view.Signer.SignedAt.Equal(d.now) {
			t.Errorf("view = %+v, want the name and the date", view)
		}
		if view.Signer.Email != "" || view.Form != nil || view.Answers != nil || view.Draft != nil {
			t.Errorf("view = %+v, want neither the address nor the content", view)
		}
	}
	check(DocumentSent)
	ok(t, d.complete(doc, "bob", "Bob"))
	check(DocumentCompleted)
}

// A closed document shows nobody its content, also those who can still open the link.
func TestView_Closed(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	closed := map[string]*Document{}
	for status, end := range map[string]func(*Document) error{
		DocumentDeclined: func(doc *Document) error { return d.decline(doc, "ann") },
		DocumentVoided:   func(doc *Document) error { return d.service.Void(t.Context(), user1, doc.ID, "a mistake", Meta{}) },
	} {
		closed[status] = d.sent("ann", "bob")
		ok(t, end(closed[status]))
	}

	for status, doc := range closed {
		for _, role := range []string{"ann", "bob"} {
			view := d.view(d.token(doc, role))
			if view.Status != status || view.Form != nil || view.Message != "" || view.Answers != nil || view.Draft != nil || view.Consent != nil || view.Signer.Email != "" {
				t.Errorf("%s, %s: view = %+v, want the state and no content", status, role, view)
			}
			if waiting := role == "bob"; waiting != (view.Signer.Status == SignerWaiting) || waiting != (view.Signer.Name == "") {
				t.Errorf("%s, %s: signer = %+v", status, role, view.Signer)
			}
		}
	}
	if signer := d.view(d.token(closed[DocumentDeclined], "ann")).Signer; signer.Status != SignerDeclined || signer.DeclinedAt == nil || !signer.DeclinedAt.Equal(d.now) {
		t.Errorf("signer = %+v, want the time of the refusal", signer)
	}
}
