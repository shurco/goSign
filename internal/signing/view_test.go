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
