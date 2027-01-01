package signing

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func (d *desk) link(signerID string) string {
	d.t.Helper()

	link, err := d.service.Link(d.t.Context(), user1, signerID, Meta{})
	if err != nil {
		d.t.Fatalf("link: %v", err)
	}
	token, found := strings.CutPrefix(link, "https://app.example.com/s/")
	if !found || len(token) != 43 { // 32 bytes
		d.t.Fatalf("link = %q", link)
	}
	return token
}

// opens tells whether the token is the one of the signer in the database.
func (d *desk) opens(token, signerID string) bool {
	d.t.Helper()

	return d.text(`SELECT coalesce(token_hash = sha256(convert_to($2, 'UTF8')), false)::text FROM signer WHERE id = $1`, signerID, token) == "true"
}

func TestToken_NotStored(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	post := d.usePost()
	sent := d.send(d.create(d.mailInput("ann", "bob")).ID)
	if emails := post.run(0); len(emails) != 1 || !strings.Contains(emails[0].Text, d.token(sent, "ann")) {
		t.Fatalf("emails = %+v, want one to ann with the link", emails)
	}

	for _, signer := range sent.Signers {
		token := d.link(signer.ID)
		if !d.opens(token, signer.ID) {
			t.Errorf("the link of %s opens nothing", signer.RoleID)
		}
		found := d.text(`
			SELECT count(*)::text FROM (
				SELECT to_jsonb(signer)::text FROM signer
				UNION ALL SELECT to_jsonb(document_event)::text FROM document_event
				UNION ALL SELECT to_jsonb(job)::text FROM job
			) stored (line) WHERE position($1 IN line) > 0
		`, token)
		if found != "0" {
			t.Errorf("%s rows have the token of %s", found, signer.RoleID)
		}
	}
}

// The same address comes every time, so the one in an email stays alive.
func TestLink_Repeated(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	sent := d.send(d.create(d.input("ann", "bob")).ID)
	ann, bob := sent.Signers[0].ID, sent.Signers[1].ID

	first := d.link(ann)
	if second := d.link(strings.ToUpper(ann)); second != first {
		t.Error("the second link is another one")
	}
	if d.link(bob) == first {
		t.Error("two signers have the same link")
	}
	if got, want := d.events(sent.ID), "document.created document.sent signer.invited signer.link_issued signer.link_issued signer.link_issued"; got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
	d.wantIntact(sent.ID)
}

func TestLink_NewSecretKey(t *testing.T) {
	d := newDesk(t, "ann")
	sent := d.send(d.create(d.input("ann")).ID)
	ann := sent.Signers[0].ID
	old := d.link(ann)

	t.Cleanup(func() { testutil.UseSecretKey(t) })
	if err := secrets.SetKey([secrets.KeySize]byte{1}); err != nil {
		t.Fatal(err)
	}
	if !d.opens(old, ann) {
		t.Error("the link that was sent does not work with the new key")
	}
	renewed := d.link(ann)
	if renewed == old || !d.opens(renewed, ann) {
		t.Error("the new link does not work")
	}
	if d.link(ann) != renewed {
		t.Error("the link changes again without a new key")
	}
	if got := d.text(`SELECT token_version::text FROM signer WHERE id = $1`, ann); got != "2" {
		t.Errorf("version = %s, want 2", got)
	}
}

func TestLink_Refused(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.create(d.input("ann"))
	ann := doc.Signers[0].ID

	_, err := d.service.Link(t.Context(), user1, ann, Meta{})
	wantRefusal(t, err, 409, webutil.CodeNotSent)

	d.send(doc.ID)
	_, err = d.service.Link(t.Context(), user2, ann, Meta{})
	wantRefusal(t, err, 404, webutil.CodeNotFound)
	_, err = d.service.Link(t.Context(), user1, "no-uuid", Meta{})
	wantRefusal(t, err, 404, webutil.CodeNotFound)

	if got, want := d.events(doc.ID), "document.created document.sent signer.invited"; got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
}

// A withdrawn draft has nothing to show. A sent document still says what has become of it.
func TestLink_Closed(t *testing.T) {
	d := newDesk(t, "ann")
	draft, sent := d.create(d.input("ann")), d.sent("ann")
	for _, doc := range []*Document{draft, sent} {
		ok(t, d.service.Void(t.Context(), user1, doc.ID, "a mistake", Meta{}))
	}

	_, err := d.service.Link(t.Context(), user1, draft.Signers[0].ID, Meta{})
	wantRefusal(t, err, 410, webutil.CodeVoided)
	d.wantEvents(draft.ID, "document.created document.voided")
	if got := d.text(`SELECT count(token_hash)::text FROM signer WHERE document_id = $1`, draft.ID); got != "0" {
		t.Error("a signer of a withdrawn draft has got a token")
	}
	if view := d.view(d.link(sent.Signers[0].ID)); view.Status != DocumentVoided {
		t.Errorf("view = %+v, want that it was withdrawn", view)
	}
	d.wantIntact(sent.ID)
}

// The request finds the signer by the old link and then waits, while the sender changes the link.
func TestToken_ReplacedWhileWaiting(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	old, answer := d.token(doc, "ann"), make(chan error, 1)
	ok(t, pgx.BeginFunc(t.Context(), d.pool, func(tx pgx.Tx) error {
		_, signer, err := lockSigner(t.Context(), tx, user1.OrgID, doc.Signers[0].ID)
		if err != nil {
			return err
		}
		go func() { answer <- d.service.Open(t.Context(), old, Meta{}) }()
		for waiting := "0"; waiting == "0" && len(answer) == 0; {
			waiting = d.text(`SELECT count(*)::text FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`)
		}
		_, err = setToken(t.Context(), tx, signer.ID, signer.tokenVersion+1)
		return err
	}))

	wantRefusal(t, <-answer, 404, webutil.CodeNotFound)
	d.wantEvents(doc.ID, "document.created document.sent signer.invited")
}
