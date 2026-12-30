package signing

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

var agreed = Consent{Version: consents[0].Version, Locale: "en"}

// sent is a document from the template that these roles sign one after another.
func (d *desk) sent(roles ...string) *Document {
	d.t.Helper()

	return d.send(d.create(d.input(roles...)).ID)
}

// sentTogether is the same for signers whose turn comes at the same time.
func (d *desk) sentTogether(roles ...string) *Document {
	d.t.Helper()

	in := d.input(roles...)
	for i := range in.Signers {
		in.Signers[i].Position = 1
	}
	return d.send(d.create(in).ID)
}

// sentForm is a document with the form and without a template. Its page is the one of the desk.
func (d *desk) sentForm(form *docform.Form, roles ...string) *Document {
	d.t.Helper()

	d.exec(`WITH blob AS (INSERT INTO storage_blob (filename, byte_size) VALUES ('0.jpg', 1) RETURNING id)
		INSERT INTO storage_attachment (id, blob_id, record_type, record_id, name, service_name)
		SELECT $1::uuid, id, 'Template', $2::uuid, 'documents', 'disk' FROM blob`, d.page, d.template)
	return d.send(d.create(CreateInput{Form: form, Signers: d.input(roles...).Signers}).ID)
}

func (d *desk) signer(doc *Document, role string) Signer {
	d.t.Helper()

	i := slices.IndexFunc(doc.Signers, func(signer Signer) bool { return signer.RoleID == role })
	if i < 0 {
		d.t.Fatalf("no signer %q", role)
	}
	return doc.Signers[i]
}

// token is the one in the link of the signer.
func (d *desk) token(doc *Document, role string) string {
	d.t.Helper()

	signer := d.signer(doc, role)
	return signerToken(signer.ID, signer.tokenVersion)
}

// complete signs with a name in the text field that the template has for the role.
func (d *desk) complete(doc *Document, role, name string) error {
	d.t.Helper()

	return d.service.Complete(d.t.Context(), d.token(doc, role), CompleteInput{
		Values: map[string]any{"field-" + role: name}, Consent: agreed,
	}, Meta{})
}

func (d *desk) view(token string) *View {
	d.t.Helper()

	view, err := d.service.View(d.t.Context(), token)
	if err != nil {
		d.t.Fatalf("view: %v", err)
	}
	return view
}

// rows is everything that is stored about a document, to see that nothing has changed.
func (d *desk) rows(docID string) string {
	d.t.Helper()

	return d.text(`
		SELECT to_json(document)::text || (SELECT string_agg(to_json(signer)::text, ' ' ORDER BY role_id) FROM signer WHERE document_id = $1)
			|| (SELECT count(*) FROM document_event WHERE document_id = $1)
		FROM document WHERE id = $1
	`, docID)
}

func (d *desk) wantEvents(docID, want string) {
	d.t.Helper()

	if got := d.events(docID); got != want {
		d.t.Errorf("events = %q, want %q", got, want)
	}
}

func ok(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestSigner_UnknownToken(t *testing.T) {
	d := newDesk(t, "ann")
	d.sent("ann")

	for _, token := range []string{"", "unknown", signerToken("unknown", 1)} {
		_, err := d.service.View(t.Context(), token)
		wantRefusal(t, err, 404, webutil.CodeNotFound)
		wantRefusal(t, d.service.Open(t.Context(), token, Meta{}), 404, webutil.CodeNotFound)
		wantRefusal(t, d.service.Identify(t.Context(), token, "", "", Meta{}), 404, webutil.CodeNotFound)
		wantRefusal(t, d.service.SaveDraft(t.Context(), token, nil), 404, webutil.CodeNotFound)
		wantRefusal(t, d.service.Complete(t.Context(), token, CompleteInput{}, Meta{}), 404, webutil.CodeNotFound)
	}
}

func TestSigner_Waiting(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	bob, before := d.token(doc, "bob"), d.rows(doc.ID)

	wantRefusal(t, d.service.Open(t.Context(), bob, Meta{}), 409, webutil.CodeNotYourTurn)
	wantRefusal(t, d.service.Identify(t.Context(), bob, "Bob", "bob@example.com", Meta{}), 409, webutil.CodeNotYourTurn)
	wantRefusal(t, d.service.SaveDraft(t.Context(), bob, map[string]any{"field-bob": "x"}), 409, webutil.CodeNotYourTurn)
	if d.rows(doc.ID) != before {
		t.Error("a signer has changed the document before their turn")
	}
}

func TestOpen(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	ann := d.token(doc, "ann")

	ok(t, d.service.Open(t.Context(), ann, Meta{IP: "192.0.2.7", UserAgent: "browser\x00"}))
	if got := d.text(`SELECT status || ' ' || ip || ' ' || user_agent || ' ' || (opened_at = $2) FROM signer WHERE document_id = $1`, doc.ID, d.now); got != "opened 192.0.2.7 browser true" {
		t.Errorf("signer = %q", got)
	}
	if got := d.text(`SELECT body->'actor'->>'kind' || ' ' || (body->'actor'->>'name') FROM document_event WHERE document_id = $1 AND type = 'signer.opened'`, doc.ID); got != "signer Signer ann" {
		t.Errorf("actor = %q", got)
	}

	before := d.rows(doc.ID)
	ok(t, d.service.Open(t.Context(), ann, Meta{IP: "192.0.2.8"}))
	if d.rows(doc.ID) != before {
		t.Error("the second opening has changed something")
	}

	ok(t, d.complete(doc, "ann", "Ann"))
	wantRefusal(t, d.service.Open(t.Context(), ann, Meta{}), 409, webutil.CodeCompleted)
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.opened signer.signed document.completed")
	d.wantIntact(doc.ID)
}

func TestIdentify(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann") // the sender has given a name and no address
	ann := d.token(doc, "ann")
	identify := func(name, email string) error {
		return d.service.Identify(t.Context(), ann, name, email, Meta{IP: "192.0.2.7"})
	}

	wantRefusal(t, identify(" ", "ann@example.com"), 400, webutil.CodeValidationFailed)
	wantRefusal(t, identify("Ann", "no address"), 400, webutil.CodeValidationFailed)

	ok(t, identify(" Ann Lee ", "ann@example.com "))
	ok(t, identify("Ann Lee", "ann@example.com")) // again, because the answer was lost
	wantRefusal(t, identify("Eve", "eve@example.com"), 409, webutil.CodeAlreadyIdentified)

	signer := d.load(doc.ID).Signers[0]
	if signer.Name != "Ann Lee" || signer.Email != "ann@example.com" || signer.Status != SignerInvited {
		t.Errorf("signer = %+v", signer)
	}
	var data changedData
	raw := d.text(`SELECT body->>'data' FROM document_event WHERE document_id = $1 AND type = 'signer.changed'`, doc.ID)
	ok(t, json.Unmarshal([]byte(raw), &data))
	want := changedData{Old: contact{Name: "Signer ann"}, New: contact{Name: "Ann Lee", Email: "ann@example.com"}}
	if data != want {
		t.Errorf("data = %s, want %+v", raw, want)
	}
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.changed")
	d.wantIntact(doc.ID)
}

func TestSaveDraft(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	ann := d.token(doc, "ann")
	draft := func(value string) map[string]any { return map[string]any{"field-ann": value} }

	if got := d.view(ann).Draft; len(got) != 0 {
		t.Errorf("draft = %v, want none", got)
	}
	ok(t, d.service.SaveDraft(t.Context(), ann, draft("first")))
	ok(t, d.service.SaveDraft(t.Context(), ann, draft("second")))
	fields := wantRefusal(t, d.service.SaveDraft(t.Context(), ann, draft(strings.Repeat("a", 5<<20))), 422, webutil.CodeFieldsInvalid)
	if fields[docform.AllFields] == "" {
		t.Errorf("fields = %v", fields)
	}
	if got := d.view(ann).Draft["field-ann"]; got != "second" {
		t.Errorf("draft = %v, want the last one that was stored", got)
	}
	d.wantEvents(doc.ID, "document.created document.sent signer.invited")

	ok(t, d.complete(doc, "ann", "Ann"))
	wantRefusal(t, d.service.SaveDraft(t.Context(), ann, draft("late")), 409, webutil.CodeAlreadySigned)
	d.wantIntact(doc.ID)
}
