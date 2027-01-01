package signing

import (
	"strings"
	"testing"

	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func (d *desk) decline(doc *Document, role string) error {
	d.t.Helper()

	return d.service.Decline(d.t.Context(), d.token(doc, role), "wrong price", Meta{IP: "192.0.2.7", UserAgent: "browser", Location: "Riga"})
}

// One refusal closes the document, also when the others sign at the same time.
func TestDecline(t *testing.T) {
	d := newDesk(t, "ann", "bob", "eve")
	doc := d.sentTogether("ann", "bob", "eve")
	ok(t, d.complete(doc, "ann", "Ann"))

	ok(t, d.decline(doc, "bob"))
	if got := d.text(`SELECT concat_ws(' ', status, finished_at = $2) FROM document WHERE id = $1`, doc.ID, d.now); got != "declined t" {
		t.Errorf("document = %q", got)
	}
	if got := d.text(`SELECT concat_ws(' ', status, declined_at = $2, ip, user_agent, location, decline_reason) FROM signer WHERE document_id = $1 AND role_id = 'bob'`, doc.ID, d.now); got != "declined t 192.0.2.7 browser Riga wrong price" {
		t.Errorf("signer = %q", got)
	}
	for _, event := range []string{EventSignerDeclined, EventDocumentDeclined} {
		if got := d.text(`SELECT body->'data'->>'reason' FROM document_event WHERE document_id = $1 AND type = $2`, doc.ID, event); got != "wrong price" {
			t.Errorf("reason of %s = %q", event, got)
		}
	}
	wantRefusal(t, d.complete(doc, "eve", "Eve"), 409, webutil.CodeDeclined)
	wantRefusal(t, d.decline(doc, "bob"), 409, webutil.CodeDeclined)
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.invited signer.invited "+
		"signer.opened signer.signed signer.declined document.declined")
	d.wantIntact(doc.ID)
}

func TestDecline_AfterSigned(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	ok(t, d.complete(doc, "ann", "Ann"))
	before := d.rows(doc.ID)

	wantRefusal(t, d.decline(doc, "ann"), 409, webutil.CodeAlreadySigned)
	if d.rows(doc.ID) != before {
		t.Error("the refusal has changed something")
	}
	ok(t, d.complete(doc, "bob", "Bob"))
	wantRefusal(t, d.decline(doc, "ann"), 409, webutil.CodeCompleted)
}

func TestDecline_Waiting(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	doc := d.sent("ann", "bob")
	before := d.rows(doc.ID)

	wantRefusal(t, d.decline(doc, "bob"), 409, webutil.CodeNotYourTurn)
	if d.rows(doc.ID) != before {
		t.Error("the refusal has changed something")
	}
}

func TestDecline_Reason(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	decline := func(reason string) error {
		return d.service.Decline(t.Context(), d.token(doc, "ann"), reason, Meta{})
	}

	wantRefusal(t, decline(strings.Repeat("я", maxReason+1)), 400, webutil.CodeValidationFailed)
	wantRefusal(t, decline("a\x00b"), 400, webutil.CodeValidationFailed)
	ok(t, decline(" ")) // nobody has to give a reason
	d.wantIntact(doc.ID)
}
