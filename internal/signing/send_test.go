package signing

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func TestSend_FreezesTemplate(t *testing.T) {
	const stored = `SELECT snapshot::text FROM document WHERE id = $1`

	d := newDesk(t, "ann")
	in := d.input("ann")
	in.Title, in.Locale = "Contract <1>", "de"
	doc := d.create(in)
	d.exec(`UPDATE template SET name = 'Changed before' WHERE id = $1`, d.template)
	sent := d.send(doc.ID)
	snapshot := d.text(stored, doc.ID)

	form := sent.Form
	if sent.Status != DocumentSent || form == nil || form.Version != 1 || form.Title != "Contract <1>" || form.Locale != "de" || form.Timezone != "UTC" {
		t.Fatalf("document = %+v, form = %+v", sent, form)
	}
	if len(form.Pages) != 1 || form.Pages[0].FileID != d.page || form.Pages[0].SHA256 != hexSum("the first page") {
		t.Errorf("pages = %+v, want the hash of the file", form.Pages)
	}
	if len(form.Fields) != 1 || form.Fields[0].ID != "field-ann" {
		t.Errorf("fields = %+v", form.Fields)
	}

	d.exec(`UPDATE template SET name = 'Changed', content = '{"version":1}', archived_at = now() WHERE id = $1`, d.template)
	if got := d.text(stored, doc.ID); got != snapshot {
		t.Errorf("snapshot = %s\nwant %s", got, snapshot)
	}
	d.wantIntact(doc.ID)
}

func TestSend_SingleSigner(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.create(d.input("ann"))
	sent := d.send(doc.ID)

	signer := sent.Signers[0]
	if signer.Position != 1 || signer.Status != SignerInvited || signer.tokenHash == nil {
		t.Errorf("signer = %+v, want an invited one with a token", signer)
	}
	if got := d.text(`SELECT (sent_at = $2 AND (SELECT invited_at FROM signer WHERE document_id = $1) = $2)::text FROM document WHERE id = $1`, doc.ID, d.now); got != "true" {
		t.Error("the times in the columns are not the time of the sending")
	}
	if got := d.text(`SELECT body->>'ip' FROM document_event WHERE document_id = $1 AND seq = 2`, doc.ID); got != "192.0.2.1" {
		t.Errorf("ip = %q", got)
	}
	d.wantIntact(doc.ID)
}

func TestSend_Order(t *testing.T) {
	for name, c := range map[string]struct {
		positions [3]int
		want      string
	}{
		"one after another": {[3]int{2, 1, 3}, "ann waiting, bob invited, eve waiting"},
		"at the same time":  {[3]int{1, 1, 1}, "ann invited, bob invited, eve invited"},
		"two and one":       {[3]int{1, 1, 2}, "ann invited, bob invited, eve waiting"},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesk(t, "ann", "bob", "eve")
			in := d.input("ann", "bob", "eve")
			for i, position := range c.positions {
				in.Signers[i].Position = position
			}
			doc := d.create(in)
			d.send(doc.ID)

			if got := d.text(`SELECT string_agg(role_id || ' ' || status, ', ' ORDER BY role_id) FROM signer WHERE document_id = $1`, doc.ID); got != c.want {
				t.Errorf("signers = %q, want %q", got, c.want)
			}
			if got := d.text(`SELECT count(token_hash)::text FROM signer WHERE document_id = $1`, doc.ID); got != "3" {
				t.Errorf("%s signers have a token, want all: a link of a waiting one can be given out", got)
			}
			d.wantIntact(doc.ID)
		})
	}
}

func TestSend_MailNotReady(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	in := d.input("ann", "bob")
	in.Signers[1].Delivery, in.Signers[1].Email = "email", "bob@example.com" // also if it is not his turn
	doc := d.create(in)

	wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 503, webutil.CodeEmailNotConfigured)
	if got := d.load(doc.ID); got.Status != DocumentDraft || got.Form != nil || d.events(doc.ID) != EventDocumentCreated {
		t.Errorf("document = %+v, want the draft as it was", got)
	}

	d.useMail(25)
	d.send(doc.ID)
}

func TestSend_Twice(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	doc := d.create(d.mailInput("ann"))

	errs := make([]error, 10)
	var calls sync.WaitGroup
	for i := range errs {
		calls.Go(func() { errs[i] = d.service.Send(t.Context(), user1, doc.ID, Meta{}) })
	}
	calls.Wait()

	sent := 0
	for _, err := range errs {
		if err == nil {
			sent++
		} else if !errors.Is(err, documentErrors[DocumentSent]) {
			t.Errorf("error = %v, want that it is already sent", err)
		}
	}
	if sent != 1 {
		t.Errorf("%d calls have sent the document, want 1", sent)
	}
	if got, want := d.events(doc.ID), "document.created document.sent signer.invited"; got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
	d.wantWebhooks(doc.ID, "document.created:1 document.sent:2")
	post.want(0, "ann@example.com"+invited)
	d.wantIntact(doc.ID)
}

func TestSend_Problems(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	in := d.input("ann", "eve")
	in.Signers[0].Delivery = "email"
	past := d.now
	in.ExpiresAt = &past
	doc := d.create(in)
	d.exec(`UPDATE template SET content = jsonb_set(content, '{fields,0,type}', '"payment"') WHERE id = $1`, d.template)
	d.givePage(user2.OrgID)

	fields := wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 422, webutil.CodeFieldsInvalid)
	if !strings.Contains(fields["field-ann"], "payment") {
		t.Errorf("fields = %q, want the type of the field", fields)
	}
	for _, want := range []string{`"Signer ann" has no email address`, `no signer "eve"`, `Nobody signs as "bob"`, "deadline", "page 1"} {
		if !strings.Contains(fields[""], want) {
			t.Errorf("problems of the document = %q, want %q", fields[""], want)
		}
	}
	if got := d.load(doc.ID).Status; got != DocumentDraft {
		t.Errorf("status = %q, want a draft", got)
	}
}

func TestSend_NamesTheRole(t *testing.T) {
	d := newDesk(t, "ann")
	d.exec(`UPDATE template SET content = jsonb_set(content, '{roles}', '[{"id":"ann","name":"Tenant"}]') WHERE id = $1`, d.template)
	in := d.mailInput("ann")
	in.Signers[0].Name, in.Signers[0].Email = "", ""
	doc := d.create(in)

	fields := wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 422, webutil.CodeFieldsInvalid)
	if !strings.Contains(fields[""], `"Tenant" has no email address`) {
		t.Errorf("fields = %q, want the name of the role", fields)
	}
}

// The files are read after the first look at the deadline.
func TestSend_LateMeanwhile(t *testing.T) {
	d := newDesk(t, "ann")
	deadline := d.now.Add(time.Second)
	in := d.input("ann")
	in.ExpiresAt = &deadline
	doc := d.create(in)

	pages := d.service.opts.Pages
	d.service.opts.Pages = func(ctx context.Context, orgID string, ids []string) (map[string]queries.File, error) {
		d.now = deadline
		return pages(ctx, orgID, ids)
	}
	fields := wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 422, webutil.CodeFieldsInvalid)
	if fields[""] != msgLate {
		t.Errorf("fields = %q, want the deadline", fields)
	}
	d.wantStatus(doc.ID, DocumentDraft)
}

func TestSend_NoSigners(t *testing.T) {
	d := newDesk(t)
	doc := d.create(d.input())

	fields := wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 422, webutil.CodeFieldsInvalid)
	if !strings.Contains(fields[""], "no signers") {
		t.Errorf("fields = %q", fields)
	}
}

func TestSend_ArchivedTemplate(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.create(d.input("ann"))
	d.exec(`UPDATE template SET archived_at = now() WHERE id = $1`, d.template)

	err := d.service.Send(t.Context(), user1, doc.ID, Meta{})
	wantRefusal(t, err, 404, webutil.CodeNotFound)
	if err.Error() != "Template not found" || d.load(doc.ID).Status != DocumentDraft {
		t.Errorf("error = %v, want one about the template, and the draft stays", err)
	}
}

func TestSend_Foreign(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.create(d.input("ann"))

	wantRefusal(t, d.service.Send(t.Context(), user2, doc.ID, Meta{}), 404, webutil.CodeNotFound)
	wantRefusal(t, d.service.Send(t.Context(), user1, "no-uuid", Meta{}), 404, webutil.CodeNotFound)
	if got := d.load(doc.ID).Status; got != DocumentDraft {
		t.Errorf("status = %q, want a draft", got)
	}
}

// A form without a template can name any file. Only the pages of the own organization get in.
func TestSend_OwnForm(t *testing.T) {
	d := newDesk(t, "ann")
	in := CreateInput{Form: d.ownForm(d.page), Signers: d.input("ann").Signers}
	doc := d.create(in)
	in.Form = d.ownForm("../../secret")
	broken := d.create(in)

	d.givePage(user2.OrgID)
	for _, id := range []string{doc.ID, broken.ID} {
		fields := wantRefusal(t, d.service.Send(t.Context(), user1, id, Meta{}), 422, webutil.CodeFieldsInvalid)
		if !strings.Contains(fields[""], "page 1") {
			t.Errorf("fields = %q, want the page", fields)
		}
	}

	d.givePage(user1.OrgID)
	sent := d.send(doc.ID)
	if sent.Form.Pages[0].SHA256 != hexSum("the first page") {
		t.Errorf("hash of the page = %q, want the one of the file", sent.Form.Pages[0].SHA256)
	}
	d.wantIntact(doc.ID)
}

// The editor can remove the last page. A form with a file field alone passes every check of the form.
func TestSend_NoPages(t *testing.T) {
	d := newDesk(t, "ann")
	form := d.ownForm(d.page)
	form.Pages = nil
	form.Fields = []docform.Field{{ID: "scan", Type: docform.TypeFile, RoleID: "ann"}}
	doc := d.create(CreateInput{Form: form, Signers: d.input("ann").Signers})

	fields := wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 422, webutil.CodeFieldsInvalid)
	if !strings.Contains(fields[""], "no pages") {
		t.Errorf("fields = %q, want the pages", fields)
	}
	d.wantStatus(doc.ID, DocumentDraft)
}

// R6: the finished file has to stay small enough to be verified.
func TestSend_PagesTooLarge(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.create(d.input("ann"))
	d.service.opts.Pages = func(context.Context, string, []string) (map[string]queries.File, error) {
		return map[string]queries.File{d.page: {Size: files.MaxPagesSize + 1, Width: 612, Height: 792}}, nil
	}

	fields := wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 422, webutil.CodeFieldsInvalid)
	if !strings.Contains(fields[""], "40 MB") {
		t.Errorf("fields = %q, want the size", fields)
	}
}

// The form is read before the document is locked. A change in between must not be lost.
func TestSend_ChangedMeanwhile(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.create(d.input("ann"))

	pages := d.service.opts.Pages
	d.service.opts.Pages = func(ctx context.Context, orgID string, ids []string) (map[string]queries.File, error) {
		in := d.input("ann")
		in.Title = "Changed"
		if _, err := d.service.UpdateDraft(ctx, user1, d.load(doc.ID), in); err != nil {
			t.Error(err)
		}
		return pages(ctx, orgID, ids)
	}
	wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 409, webutil.CodeDraftChanged)

	d.service.opts.Pages = pages
	if sent := d.send(doc.ID); sent.Form.Title != "Changed" {
		t.Errorf("title = %q, want the new one", sent.Form.Title)
	}
}
