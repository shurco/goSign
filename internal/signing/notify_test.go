package signing

import (
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/internal/testutil"
)

func TestNotify_RetryAfterSMTPError(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	d.useMail(1) // nobody answers there
	doc := d.send(d.create(d.mailInput("ann")).ID)

	post.want(0)
	if n := d.notified(doc.ID); n != 0 {
		t.Errorf("%d events of an email that was not sent", n)
	}
	d.useMail(post.server.Port)
	post.want(time.Minute, "ann@example.com"+invited)
	post.want(time.Hour)
	if n := d.notified(doc.ID); n != 1 {
		t.Errorf("%d events of the email, want 1", n)
	}
	if got := d.text(`SELECT concat_ws(' ', body->'actor'->>'kind', body->'data'->>'template', body->'data'->>'email') FROM document_event WHERE document_id = $1 AND type = 'signer.notified'`, doc.ID); got != "system invitation ann@example.com" {
		t.Errorf("event = %q", got)
	}
	d.wantIntact(doc.ID)
}

// Between the change and its job the world goes on.
func TestNotify_SkipsClosed(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	post := d.usePost()
	sent := func() *Document {
		in := d.mailInput("ann", "bob")
		in.Signers[0].Position, in.Signers[1].Position = 1, 1
		return d.send(d.create(in).ID)
	}

	voided := sent()
	ok(t, d.service.Void(t.Context(), user1, voided.ID, "a mistake", Meta{}))
	signed := sent()
	ok(t, d.complete(signed, "ann", "Ann"))
	post.want(0, "bob@example.com"+invited)

	overdue := sent()
	d.exec(`UPDATE document SET expires_at = $2 WHERE id = $1`, overdue.ID, d.now)
	gone := jobs.SigningNotify{DocumentID: "00000000-0000-4000-8000-00000000dead", Template: templateCompleted}
	ok(t, jobs.Enqueue(t.Context(), d.pool, jobs.KindSigningNotify, gone, time.Time{}))
	post.want(0)
	if n := d.notified(voided.ID) + d.notified(overdue.ID); n != 0 {
		t.Errorf("%d events, want none", n)
	}
	if got := d.text(`SELECT count(*)::text FROM job WHERE kind = $1 AND status <> 'done'`, jobs.KindSigningNotify); got != "0" {
		t.Errorf("%s jobs are not done", got)
	}
	d.wantIntact(signed.ID)
}

// Its signers still finish the document and get it.
func TestNotify_ArchivedOrganization(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	post := d.usePost()
	doc := d.send(d.create(d.mailInput("ann", "bob")).ID)
	d.exec(`UPDATE organization SET archived_at = now() WHERE id = $1`, user1.OrgID)

	post.want(0) // no invitation
	ok(t, d.complete(doc, "ann", "Ann"))
	ok(t, d.complete(doc, "bob", "Bob"))
	d.seal(doc.ID)
	post.want(0, "ann@example.com"+finished, "bob@example.com"+finished, testutil.User1.Email+finished)
}

func TestNotify_NextSignerInvited(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	post := d.usePost()
	in := d.mailInput("ann", "bob")
	deadline := time.Date(2100, 1, 2, 3, 4, 0, 0, time.FixedZone("UTC+3", 3*60*60))
	in.Title, in.Message, in.ExpiresAt = "Contract <1>", "Please read page 2", &deadline
	doc := d.send(d.create(in).ID)
	post.want(0, "ann@example.com"+invited)

	// Nothing would invite bob later, so his invitation waits also while there is no mail server.
	d.exec(`UPDATE setting SET value = value - 'smtp_host' WHERE key = 'smtp'`)
	ok(t, d.complete(doc, "ann", "Ann"))
	d.useMail(post.server.Port)
	email := post.one("bob@example.com" + invited)
	d.wantText(email, "Signer bob", "Contract <1>", "Please read page 2", "2100-01-02 00:04 UTC", "User1 Account",
		"https://app.example.com/s/"+d.token(doc, "bob"))
	ok(t, d.complete(doc, "bob", "Bob"))
	d.wantIntact(doc.ID)
}

// The link is the same after a reminder, and a corrected address gets a new one.
func TestNotify_RemindAndUpdate(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	post := d.usePost()
	doc := d.send(d.create(d.mailInput("ann", "bob")).ID)
	post.want(0, "ann@example.com"+invited)

	d.now = d.now.Add(remindPause)
	ok(t, d.service.Remind(t.Context(), user1, doc.ID, nil, Meta{}))
	d.wantText(post.one("ann@example.com"+reminded), "https://app.example.com/s/"+d.token(doc, "ann"))

	ok(t, d.service.UpdateSigner(t.Context(), user1, d.signer(doc, "bob").ID, "Eve", "eve@example.com", "", Meta{})) // waits
	ok(t, d.service.UpdateSigner(t.Context(), user1, d.signer(doc, "ann").ID, "Ann", "new@example.com", "", Meta{}))
	d.wantText(post.one("new@example.com"+invited), "https://app.example.com/s/"+d.token(d.load(doc.ID), "ann"))
	d.wantIntact(doc.ID)
}

// Who came by a link gets it by email too, once.
func TestNotify_Identified(t *testing.T) {
	d := newDesk(t, "ann")
	identify := func(doc *Document, email string) {
		t.Helper()
		ok(t, d.service.Identify(t.Context(), d.token(doc, "ann"), "Ann", email, Meta{}))
	}
	identify(d.sent("ann"), "silent@example.com") // no mail server yet

	post := d.usePost()
	doc := d.sent("ann")
	identify(doc, "ann@example.com")
	identify(doc, "ann@example.com")
	post.want(0, "ann@example.com"+invited)
	d.wantIntact(doc.ID)
}

// The sender knew the address and not the name. The link is in the mailbox already.
func TestNotify_IdentifiedByName(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	in := d.mailInput("ann")
	in.Signers[0].Name = ""
	doc := d.send(d.create(in).ID)
	if text := post.one("ann@example.com" + invited).Text; !strings.Contains(text, "Hello,") {
		t.Errorf("email = %s, want a greeting without a name", text)
	}

	ok(t, d.service.Identify(t.Context(), d.token(doc, "ann"), "Ann", "ann@example.com", Meta{}))
	post.want(0)
	d.wantIntact(doc.ID)
}

// The signer types their name while the first invitation waits for the mail server: it still goes out.
func TestNotify_IdentifiedByNameBeforeTheEmail(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	in := d.mailInput("ann")
	in.Signers[0].Name = ""
	doc := d.send(d.create(in).ID)

	ok(t, d.service.Identify(t.Context(), d.token(doc, "ann"), "Ann", "ann@example.com", Meta{}))
	post.want(0, "ann@example.com"+invited)
	d.wantIntact(doc.ID)
}

// The first invitation still waits for the mail server when the sender corrects the address.
func TestNotify_OutdatedInvitation(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	doc := d.send(d.create(d.mailInput("ann")).ID)
	ok(t, d.service.UpdateSigner(t.Context(), user1, doc.Signers[0].ID, "Ann", "new@example.com", "", Meta{}))
	post.want(0, "new@example.com"+invited)
	d.wantIntact(doc.ID)
}

func TestNotify_Completed(t *testing.T) {
	d := newDesk(t, "ann", "bob", "eve")
	post := d.usePost()
	// Bob gets the link from the sender, and the document by email. Eve has no address.
	complete := func(p authz.Principal, annEmail string) {
		t.Helper()
		in := d.input("ann", "bob", "eve")
		in.Signers[0].Email, in.Signers[1].Email = annEmail, "bob@example.com"
		doc, err := d.service.Create(t.Context(), p, in, Meta{})
		ok(t, err)
		d.send(doc.ID)
		doc = d.load(doc.ID)
		for _, role := range []string{"ann", "bob", "eve"} {
			ok(t, d.complete(doc, role, role))
		}
		d.seal(doc.ID)
	}

	complete(user1, "ann@example.com")
	emails := post.run(0)
	if len(emails) != 3 {
		t.Fatalf("emails = %+v, want three", emails)
	}
	for _, email := range emails {
		if author := email.To == testutil.User1.Email; author == strings.Contains(email.Text, "/s/") {
			t.Errorf("email to %s = %s, want a link for signers only", email.To, email.Text)
		} else if author {
			d.wantText(email, "Hello "+testutil.User1.Name)
		}
	}

	both := strings.ToUpper(testutil.User1.Email) // the author signs too: one address, one email
	complete(user1, both)
	post.want(0, both+finished, "bob@example.com"+finished)
	complete(apiKey, "ann@example.com") // has no address
	post.want(0, "ann@example.com"+finished, "bob@example.com"+finished)
	complete(user1, "ann@example.com")
	d.exec(`UPDATE "user" SET archived_at = now() WHERE id = $1`, user1.UserID)
	post.want(0, "ann@example.com"+finished, "bob@example.com"+finished)
}

func TestNotify_Declined(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	doc := d.sent("ann")
	ok(t, d.decline(doc, "ann"))

	email := post.one(testutil.User1.Email + refused)
	d.wantText(email, "Contract", "Declined by: Signer ann", "Reason: wrong price")
	d.wantIntact(doc.ID)

	// The author has left the organization, and is still a user.
	other := d.sent("ann")
	d.exec(`DELETE FROM organization_member WHERE organization_id = $1 AND user_id = $2`, user1.OrgID, user1.UserID)
	ok(t, d.decline(other, "ann"))
	post.want(0)
}

// The language is the one of the document.
func TestNotify_Expired(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	deadline := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC) // later than the clock of the machine
	in := d.input("ann")
	in.Locale, in.ExpiresAt = "de", &deadline
	doc := d.send(d.create(in).ID)

	d.runExpiry(deadline)
	email := post.one(testutil.User1.Email + " Die Frist Ihres Dokuments ist abgelaufen")
	d.wantText(email, "Contract", "2100-01-01 00:00 UTC")
	d.wantStatus(doc.ID, DocumentExpired)
}

// Without a mail server nobody hears of the end. The log says so once, without an address.
func TestNotify_NotConfigured(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	in := d.input("ann", "bob")
	in.Signers[0].Email, in.Signers[1].Phone = "ann@example.com", "+15550101"
	doc := d.send(d.create(in).ID)

	log := testutil.CaptureLog(t)
	ok(t, d.complete(doc, "ann", "Ann"))
	if log.Len() != 0 {
		t.Errorf("log before the end = %s", log)
	}
	ok(t, d.complete(doc, "bob", "Bob"))
	d.seal(doc.ID)
	line := log.String()
	if strings.Count(line, "\n") != 1 || !strings.Contains(line, doc.ID) || !strings.Contains(line, `"people":3`) {
		t.Errorf("log = %s, want one line with the document, for two signers and the author", line)
	}
	if strings.Contains(line, "@") || strings.Contains(line, "+1555") || strings.Contains(line, d.token(doc, "ann")) {
		t.Errorf("log = %s, want no address and no link", line)
	}
	if got := d.text(`SELECT count(*)::text FROM job WHERE kind = $1`, jobs.KindSigningNotify); got != "0" {
		t.Errorf("%s messages in the queue, want none", got)
	}
}

func TestNotify_NewSecretKey(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	doc := d.send(d.create(d.mailInput("ann")).ID)

	t.Cleanup(func() { testutil.UseSecretKey(t) })
	if err := secrets.SetKey([secrets.KeySize]byte{1}); err != nil {
		t.Fatal(err)
	}
	email := post.one("ann@example.com" + invited)
	renewed := d.load(doc.ID)
	token := d.token(renewed, "ann")
	d.wantText(email, token)
	if !d.opens(token, renewed.Signers[0].ID) {
		t.Error("the link in the email does not work")
	}
}

// The signing page promises the finished document only where the server will send it.
func TestReceipt_Mailed(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	in := d.input("ann", "bob")
	in.Signers[0].Email = "ann@example.com" // bob has no address
	doc := d.send(d.create(in).ID)
	ok(t, d.complete(doc, "ann", "ann"))
	ok(t, d.complete(doc, "bob", "bob"))

	mailed := func(role string) bool {
		receipt, err := d.service.Receipt(t.Context(), d.token(doc, role))
		ok(t, err)
		return receipt.Mailed
	}
	if mailed("ann") {
		t.Error("a server without mail promises an email")
	}
	d.usePost()
	if !mailed("ann") || mailed("bob") {
		t.Errorf("mailed = %v for ann and %v for bob, want true and false", mailed("ann"), mailed("bob"))
	}
	_, err := d.pool.Exec(t.Context(), `UPDATE setting SET value = value || '{"smtp_tls":"starttls","smtp_auth":"plain","smtp_user":"u","smtp_pass":"not-encrypted"}' WHERE key = 'smtp'`)
	ok(t, err)
	if mailed("ann") {
		t.Error("a server that cannot read its mail password promises an email")
	}
}
