package signing

import (
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func TestCreate_Draft(t *testing.T) {
	d := newDesk(t, "ann")
	in := d.input("ann")
	in.Message = " Please sign "
	in.Signers[0].Email = " ann@example.com "
	doc := d.create(in)

	// The organization of the fixtures has the language en-US.
	if doc.Title != "Contract" || doc.Message != "Please sign" || doc.Locale != "en-US" || doc.Status != DocumentDraft ||
		doc.TemplateID != d.template || doc.CreatedBy != user1.UserID || doc.Form != nil || !doc.CreatedAt.Equal(d.now) {
		t.Errorf("document = %+v", doc)
	}
	if len(doc.Signers) != 1 || doc.Signers[0].Status != SignerWaiting || doc.Signers[0].Email != "ann@example.com" || doc.Signers[0].tokenHash != nil {
		t.Errorf("signers = %+v, want one who waits and has no token", doc.Signers)
	}
	if got := d.events(doc.ID); got != EventDocumentCreated {
		t.Errorf("events = %q", got)
	}
	want := `{"kind":"user","id":"` + user1.UserID + `","name":"User One","email":"user1@firmisto.local","key_id":""}`
	if got := d.text(`SELECT body->>'actor' FROM document_event WHERE document_id = $1`, doc.ID); got != want {
		t.Errorf("actor = %s, want %s", got, want)
	}
	d.wantIntact(doc.ID)
}

func TestCreate_APIKey(t *testing.T) {
	d := newDesk(t, "ann")
	doc, err := d.service.Create(t.Context(), apiKey, d.input("ann"), Meta{})
	if err != nil {
		t.Fatal(err)
	}
	if doc.CreatedBy != "" {
		t.Errorf("created by %q, want nobody", doc.CreatedBy)
	}
	if got := d.text(`SELECT body->'actor'->>'kind' FROM document_event WHERE document_id = $1`, doc.ID); got != "api_key" {
		t.Errorf("actor = %q", got)
	}
}

func TestCreate_SameIDTwice(t *testing.T) {
	d := newDesk(t, "ann")
	in := d.input("ann")
	in.ID = strings.ToUpper(uuid.NewV4().String())
	first := d.create(in)

	d.exec(`UPDATE template SET archived_at = now() WHERE id = $1`, d.template) // a repetition needs no template
	in.Title = "Another title"
	second := d.create(in)
	if second.ID != first.ID || second.Title != first.Title || !strings.EqualFold(first.ID, in.ID) {
		t.Errorf("second = %+v, want the first: %+v", second, first)
	}

	foreign := CreateInput{ID: in.ID, Title: "Foreign", Form: d.ownForm(d.page)}
	_, err := d.service.Create(t.Context(), user2, foreign, Meta{})
	wantRefusal(t, err, 404, webutil.CodeNotFound)

	if got := d.text(`SELECT count(*) || ' ' || (SELECT count(*) FROM signer) || ' ' || (SELECT count(*) FROM document_event) FROM document`); got != "1 1 1" {
		t.Errorf("documents, signers and events = %s, want one of each", got)
	}
}

func TestCreate_SameIDAtOnce(t *testing.T) {
	d := newDesk(t, "ann")
	in := d.input("ann")
	in.ID, in.Send = uuid.NewV4().String(), true
	create := func() error {
		doc, err := d.service.Create(t.Context(), user1, in, Meta{})
		if err == nil && (doc.ID != in.ID || doc.Status != DocumentSent) {
			t.Errorf("document = %+v, want the sent one", doc)
		}
		return err
	}
	for _, err := range atOnce(create, create, create) {
		ok(t, err)
	}
	d.wantEvents(in.ID, "document.created document.sent signer.invited")
	d.wantIntact(in.ID)
}

func TestCreate_ForeignTemplate(t *testing.T) {
	d := newDesk(t, "ann")

	_, err := d.service.Create(t.Context(), user2, d.input("ann"), Meta{})
	wantRefusal(t, err, 404, webutil.CodeNotFound)

	in := d.input("ann")
	in.TemplateID = "no-uuid"
	_, err = d.service.Create(t.Context(), user1, in, Meta{})
	wantRefusal(t, err, 404, webutil.CodeNotFound)

	d.exec(`UPDATE template SET archived_at = now() WHERE id = $1`, d.template)
	_, err = d.service.Create(t.Context(), user1, d.input("ann"), Meta{})
	wantRefusal(t, err, 404, webutil.CodeNotFound)

	if got := d.text(`SELECT count(*)::text FROM document`); got != "0" {
		t.Errorf("%s documents, want none", got)
	}
}

func TestCreate_BadInput(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	for name, change := range map[string]func(in *CreateInput){
		"id is no UUID":      func(in *CreateInput) { in.ID = "1" },
		"no form":            func(in *CreateInput) { in.TemplateID = "" },
		"template and form":  func(in *CreateInput) { in.Form = d.ownForm(d.page) },
		"no title":           func(in *CreateInput) { in.TemplateID, in.Form = "", &docform.Form{} },
		"no role":            func(in *CreateInput) { in.Signers[1].RoleID = "" },
		"role twice":         func(in *CreateInput) { in.Signers[1].RoleID = "ann" },
		"email with a name":  func(in *CreateInput) { in.Signers[1].Email = "Bob <bob@example.com>" },
		"unknown delivery":   func(in *CreateInput) { in.Signers[1].Delivery = "sms" },
		"no delivery":        func(in *CreateInput) { in.Signers[1].Delivery = "" },
		"negative position":  func(in *CreateInput) { in.Signers[1].Position = -1 },
		"only one has place": func(in *CreateInput) { in.Signers[1].Position = 2 },
	} {
		t.Run(name, func(t *testing.T) {
			in := d.input("ann", "bob")
			change(&in)
			_, err := d.service.Create(t.Context(), user1, in, Meta{})
			wantRefusal(t, err, 400, webutil.CodeValidationFailed)
		})
	}
	if got := d.text(`SELECT count(*)::text FROM document`); got != "0" {
		t.Errorf("%s documents, want none", got)
	}
}

func TestNewSigners_Positions(t *testing.T) {
	for _, c := range []struct{ given, want []int }{
		{[]int{0}, []int{1}},
		{[]int{0, 0, 0}, []int{1, 2, 3}},
		{[]int{1, 1, 1}, []int{1, 1, 1}},
		{[]int{3, 1, 2}, []int{3, 1, 2}},
		{[]int{20, 10, 20}, []int{2, 1, 2}},
		{[]int{5}, []int{1}},
		{nil, nil},
	} {
		var inputs []SignerInput
		for i, position := range c.given {
			inputs = append(inputs, SignerInput{RoleID: string(rune('a' + i)), Position: position})
		}
		signers, err := newSigners(inputs)
		var got []int
		for _, signer := range signers {
			got = append(got, signer.Position)
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%v became %v, %v, want %v", c.given, got, err, c.want)
		}
	}
}

// A document is created and sent, or there is none.
func TestCreate_Send(t *testing.T) {
	d := newDesk(t, "ann")
	in := d.input("ann")
	in.Send = true

	d.givePage(user2.OrgID)
	_, err := d.service.Create(t.Context(), user1, in, Meta{})
	wantRefusal(t, err, 422, webutil.CodeFieldsInvalid)
	if got := d.text(`SELECT count(*)::text FROM document`); got != "0" {
		t.Errorf("%s documents after a refusal, want none", got)
	}

	d.givePage(user1.OrgID)
	doc := d.create(in)
	if doc.Status != DocumentSent || doc.Signers[0].Status != SignerInvited || doc.Form == nil {
		t.Errorf("document = %+v, want a sent one", doc)
	}
	if got, want := d.events(doc.ID), "document.created document.sent signer.invited"; got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
	d.wantIntact(doc.ID)
}

func TestUpdateDraft(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.create(d.input("ann", "bob"))

	deadline := d.now.Add(24 * time.Hour)
	in := CreateInput{Title: "New title", Message: "Hello", Locale: "de", ExpiresAt: &deadline, Form: d.ownForm(d.page)}
	in.Signers = []SignerInput{{RoleID: "ann", Name: "New Ann", Delivery: "link"}}
	updated, err := d.service.UpdateDraft(t.Context(), user1, doc, in)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != doc.ID || updated.Title != "New title" || updated.Message != "Hello" || updated.Locale != "de" ||
		updated.TemplateID != "" || updated.Form == nil || updated.Form.Title != "Own form" ||
		updated.ExpiresAt == nil || !updated.ExpiresAt.Equal(deadline) || updated.CreatedBy != user1.UserID {
		t.Errorf("document = %+v", updated)
	}
	if len(updated.Signers) != 1 || updated.Signers[0].Name != "New Ann" {
		t.Errorf("signers = %+v, want the new one only", updated.Signers)
	}
	if got := d.events(doc.ID); got != EventDocumentCreated {
		t.Errorf("events = %q, want no event of the change", got)
	}

	_, err = d.service.UpdateDraft(t.Context(), user2, updated, CreateInput{Form: d.ownForm(d.page)})
	wantRefusal(t, err, 404, webutil.CodeNotFound)

	// Two people had the draft open: the second one does not wipe out what the first has written.
	_, err = d.service.UpdateDraft(t.Context(), user1, doc, d.input("ann"))
	wantRefusal(t, err, 409, webutil.CodeDraftChanged)
	if got := d.load(doc.ID); got.Title != "New title" {
		t.Errorf("title = %q, want the one of the first change", got.Title)
	}

	if _, err := d.service.UpdateDraft(t.Context(), user1, updated, d.input("ann", "bob")); err != nil {
		t.Fatal(err)
	}
	if sent := d.send(doc.ID); len(sent.Signers) != 2 || sent.Form.Title != "Contract" {
		t.Errorf("sent = %+v, want the template again", sent)
	}
	_, err = d.service.UpdateDraft(t.Context(), user1, updated, in) // the draft was read before the sending
	wantRefusal(t, err, 409, webutil.CodeAlreadySent)
	d.wantIntact(doc.ID)
}
