package signing

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/audit"
)

func (d *desk) evidence(docID string) *Evidence {
	d.t.Helper()

	e, err := d.service.Evidence(d.t.Context(), docID)
	if err != nil {
		d.t.Fatalf("evidence: %v", err)
	}
	return e
}

// signedPicture is a completed document with a text, a signature and its number.
func (d *desk) signedPicture() (doc *Document, picture []byte) {
	d.t.Helper()

	var file bytes.Buffer
	ok(d.t, png.Encode(&file, image.NewRGBA(image.Rect(0, 0, 4, 2))))
	form := d.ownForm(d.page)
	place := []docform.Place{{PageID: "p1", W: 0.2, H: 0.1}}
	form.Fields = append(form.Fields, docform.Field{ID: "sign", Type: docform.TypeSignature, RoleID: "ann", Places: place})
	doc = d.sentForm(form, "ann")
	d.now = d.now.Add(time.Minute)
	ok(d.t, d.service.Open(d.t.Context(), d.token(doc, "ann"), Meta{IP: "192.0.2.7"}))
	d.now = d.now.Add(time.Minute)
	ok(d.t, d.service.Complete(d.t.Context(), d.token(doc, "ann"), CompleteInput{Consent: agreed, Values: map[string]any{
		"name": "Ann", "sign": "data:image/png;base64," + base64.StdEncoding.EncodeToString(file.Bytes()), "sign" + docform.SignatureIDSuffix: "SIG-0A1B2C3D",
	}}, Meta{IP: "192.0.2.8", Location: "Riga"}))
	return doc, file.Bytes()
}

func TestEvidence_Page(t *testing.T) {
	d := newDesk(t)
	sentAt := d.now
	doc, picture := d.signedPicture()
	d.seal(d.signedOther()) // another document changes nothing
	page := d.evidence(doc.ID).Page

	want := audit.Signer{
		Name: "Signer ann", Role: "Ann", SentAt: sentAt, OpenedAt: sentAt.Add(time.Minute), SignedAt: sentAt.Add(2 * time.Minute),
		IP: "192.0.2.8", Location: "Riga", Consent: "Agreed to version " + agreed.Version + " of the text, language en", Signature: picture,
		SignatureID: "SIG-0A1B2C3D",
	}
	if len(page.Signers) != 1 {
		t.Fatalf("signers = %+v, want one", page.Signers)
	}
	got := page.Signers[0]
	for _, at := range []*time.Time{&got.SentAt, &got.OpenedAt, &got.SignedAt} {
		*at = at.UTC()
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("signer = %+v\nwant %+v", got, want)
	}

	const read = `SELECT concat_ws(' ', seq, encode(hash, 'hex')) FROM document_event WHERE document_id = $1 AND type = 'document.completed'`
	if head := d.text(read, doc.ID); head != "6 "+page.Completed.Hash || page.Completed.Seq != 6 {
		t.Errorf("completed = %+v, want %s", page.Completed, head)
	}
	if page.Title != "Own form" || page.DocumentID != doc.ID || page.FormSHA256 != d.text(`SELECT encode(snapshot_sha256, 'hex') FROM document WHERE id = $1`, doc.ID) {
		t.Errorf("page = %+v", page)
	}
	who := make([]string, len(page.Events))
	for i, e := range page.Events {
		who[i] = e.Who
	}
	if got := strings.Join(who, ", "); got != strings.Repeat(testutil.User1.Name+", ", 3)+"Signer ann, Signer ann, Signer ann" {
		t.Errorf("who = %s", got)
	}
}

// signedOther is a second document that is completed.
func (d *desk) signedOther() string {
	d.t.Helper()

	doc := d.sentForm(d.ownForm(d.page), "ann")
	ok(d.t, d.service.Complete(d.t.Context(), d.token(doc, "ann"), CompleteInput{Values: map[string]any{"name": "Other"}, Consent: agreed}, Meta{}))
	return doc.ID
}

// The columns are for lists. Who changes them in the database does not change the finished file.
func TestSeal_FromJournal(t *testing.T) {
	d := newDesk(t)
	doc, _ := d.signedPicture()
	before := d.evidence(doc.ID)
	ok(t, d.service.SealFailed(t.Context(), doc.ID, "failed")) // later events are not on the page

	d.exec(`UPDATE document SET title = 'Another title', sent_at = now(), finished_at = now() WHERE id = $1`, doc.ID)
	d.exec(`UPDATE signer SET name = 'Eve', email = 'eve@example.com', ip = '198.51.100.1', location = 'Oslo', invited_at = now(), opened_at = now(), signed_at = now() WHERE document_id = $1`, doc.ID)
	after := d.evidence(doc.ID)
	if !reflect.DeepEqual(after.Page, before.Page) || !reflect.DeepEqual(after.Form, before.Form) || !reflect.DeepEqual(after.Values, before.Values) {
		t.Errorf("page = %+v\nwant %+v", after.Page, before.Page)
	}

	d.exec(`UPDATE signer SET "values" = '{"name":"Eve"}' WHERE document_id = $1`, doc.ID)
	if _, err := d.service.Evidence(t.Context(), doc.ID); !errors.Is(err, ErrJournalBroken) {
		t.Errorf("error = %v after a change of the answers, want a broken journal", err)
	}
}

func TestEvidence_ReplacedSigner(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	ok(t, d.service.Open(t.Context(), d.token(doc, "ann"), Meta{}))
	d.now = d.now.Add(time.Hour)
	ok(t, d.service.UpdateSigner(t.Context(), user1, d.signer(doc, "ann").ID, "Eve", "eve@example.com", "", Meta{}))
	ok(t, d.service.UpdateSigner(t.Context(), user1, d.signer(doc, "bob").ID, "Bob", "bob@example.com", "", Meta{}))
	replaced := d.now
	doc = d.load(doc.ID)
	d.now = d.now.Add(time.Hour)
	ok(t, d.complete(doc, "ann", "Eve"))
	ok(t, d.complete(doc, "bob", "Bob"))

	signers := d.evidence(doc.ID).Page.Signers
	if eve := signers[0]; eve.Name != "Eve" || eve.Email != "eve@example.com" || !eve.SentAt.Equal(replaced) || !eve.OpenedAt.Equal(d.now) {
		t.Errorf("signer = %+v, want the second person with the times of hers", eve)
	}
	if bob := signers[1]; bob.Name != "Bob" || bob.Email != "bob@example.com" || !bob.SentAt.Equal(d.now) {
		t.Errorf("signer = %+v, want bob, invited after eve has signed", bob)
	}
}

func TestEvidence_Refused(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.signed()
	open := d.sent("ann")
	if _, err := d.service.Evidence(t.Context(), open.ID); err == nil {
		t.Error("a document that is not completed has evidence")
	}
	d.seal(doc.ID)
	if _, err := d.service.Evidence(t.Context(), doc.ID); !errors.Is(err, ErrHasFile) {
		t.Errorf("error = %v, want that the document has its file", err)
	}
}

func TestActor_Label(t *testing.T) {
	for want, who := range map[string]actor{
		"API key key-1": {Kind: "api_key", KeyID: "key-1"},
		"Ann":           {Kind: actorSigner, Name: "Ann", Email: "ann@example.com"}, "ann@example.com": {Kind: actorSigner, Email: "ann@example.com"}, "": {Kind: actorSigner},
	} {
		if got := who.label(); got != want {
			t.Errorf("%+v: %q, want %q", who, got, want)
		}
	}
}

// An event of the system names nobody on the page of signatures.
func TestEvidence_SystemEvent(t *testing.T) {
	for kind, want := range map[string]bool{actorSystem: true, actorSigner: false} {
		input, err := newAuditPage("doc", docform.Form{}, nil, []chainEvent{{Event: Event{
			Type: EventSignerNotified, Body: []byte(`{"actor":{"kind":"` + kind + `"}}`),
		}}})
		ok(t, err)
		if got := input.Events[0]; got.System != want || got.Who != "" {
			t.Errorf("%s: system %v, who %q", kind, got.System, got.Who)
		}
	}
}

// The page shows the signature of the person, not the stamp or the initials that stand before it in the form.
func TestEvidence_SignatureBeforeStamp(t *testing.T) {
	url := func(text string) string {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(text))
	}
	p := &auditPage{values: map[string]any{}}
	for _, kind := range []string{docform.TypeStamp, docform.TypeInitials, docform.TypeSignature} {
		p.form.Fields = append(p.form.Fields, docform.Field{ID: kind, Type: kind, RoleID: "ann"})
		p.values[kind], p.values[kind+docform.SignatureIDSuffix] = url(kind), "of the "+kind
	}
	for _, want := range []string{docform.TypeSignature, docform.TypeInitials, docform.TypeStamp} {
		picture, number, err := p.signature("ann")
		if err != nil || string(picture) != want || number != "of the "+want {
			t.Errorf("picture %q, number %q, %v: want those of the %s", picture, number, err, want)
		}
		delete(p.values, want)
	}
}
