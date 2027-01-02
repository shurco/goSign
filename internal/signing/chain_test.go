package signing

import (
	"encoding/hex"
	"errors"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/testutil"
)

// rehash gives an event the hash of its changed body, as somebody who knows the rule would do.
const rehash = `UPDATE document_event SET hash = sha256(prev_hash || convert_to(body::text, 'UTF8')) WHERE document_id = $1 AND seq = $2`

func TestChain_Intact(t *testing.T) {
	pool := testutil.NewTestDB(t)

	draft := newPaper(t, pool)
	if got := draft.verify(); !got.OK || got.Events != 1 {
		t.Errorf("draft: %+v, want 1 event and no break", got)
	}

	p := completed(t, pool)
	got := p.verify()
	head := p.text(`SELECT encode(hash, 'hex') FROM document_event WHERE document_id = $1 AND seq = 10`, p.id)
	if !got.OK || got.Events != 10 || got.BrokenAt != 0 || got.Reason != "" || head != hex.EncodeToString(got.Head) {
		t.Errorf("completed: %+v, want 10 events with the head %s", got, head)
	}
}

func TestChain_NotFound(t *testing.T) {
	p := newPaper(t, testutil.NewTestDB(t))

	for name, ask := range map[string][2]string{
		"another organization": {testutil.User2.OrganizationID, p.id},
		"no document":          {testutil.User1.OrganizationID, testutil.User1.ID},
		"no UUID":              {testutil.User1.OrganizationID, "1"},
	} {
		_, err := p.service.VerifyChain(t.Context(), ask[0], ask[1])
		if fiberErr, ok := errors.AsType[*fiber.Error](err); !ok || fiberErr.Code != fiber.StatusNotFound {
			t.Errorf("%s: %v, want 404", name, err)
		}
	}
}

func TestChain_TamperBody(t *testing.T) {
	p := completed(t, testutil.NewTestDB(t))

	p.tamper(`UPDATE document_event SET body = replace(body::text, 'User One', 'User Two')::json WHERE document_id = $1 AND seq = 5`, p.id)
	p.wantBroken(5, ReasonHash)

	p.tamper(rehash, p.id, 5)
	p.wantBroken(6, ReasonPrevHash)
}

func TestChain_SwapEvents(t *testing.T) {
	p := completed(t, testutil.NewTestDB(t))

	for _, step := range [][2]int{{4, 0}, {5, 4}, {0, 5}} {
		p.tamper(`UPDATE document_event SET seq = $3 WHERE document_id = $1 AND seq = $2`, p.id, step[0], step[1])
	}
	p.wantBroken(4, ReasonPrevHash)
}

func TestChain_DeleteTail(t *testing.T) {
	pool := testutil.NewTestDB(t)
	const remove = `DELETE FROM document_event WHERE document_id = $1 AND seq >= $2`

	p := completed(t, pool)
	p.tamper(remove, p.id, 10)
	p.wantBroken(9, ReasonDocumentStatus)

	p.tamper(`UPDATE document SET status = 'sent' WHERE id = $1`, p.id)
	p.tamper(remove, p.id, 9)
	p.wantBroken(8, ReasonSignerStatus)

	p.tamper(remove, p.id, 1)
	p.wantBroken(1, ReasonSequence)

	middle := completed(t, pool)
	middle.tamper(`DELETE FROM document_event WHERE document_id = $1 AND seq = 7`, middle.id)
	middle.wantBroken(7, ReasonSequence)
}

func TestChain_EditStatus(t *testing.T) {
	p := completed(t, testutil.NewTestDB(t))

	p.tamper(`UPDATE document SET status = 'voided' WHERE id = $1`, p.id)
	p.wantBroken(10, ReasonDocumentStatus)

	p.tamper(`UPDATE document SET status = 'completed' WHERE id = $1`, p.id)
	p.tamper(`UPDATE signer SET status = 'declined' WHERE id = $1`, p.signers[0])
	p.wantBroken(10, ReasonSignerStatus)
}

// Ann is invited and Bob waits: no event but document.sent knows him.
func TestChain_EditSigners(t *testing.T) {
	pool := testutil.NewTestDB(t)

	for name, changes := range map[string][]string{
		"delete":  {`DELETE FROM signer WHERE document_id = $1 AND role_id = 'Bob'`},
		"insert":  {`INSERT INTO signer (document_id, role_id, position, delivery) VALUES ($1, 'Eve', 3, 'link')`},
		"replace": {`UPDATE signer SET id = gen_random_uuid() WHERE document_id = $1 AND role_id = 'Bob'`},
		"swap roles": {
			`UPDATE signer SET role_id = 'free' WHERE document_id = $1 AND position = 1`,
			`UPDATE signer SET role_id = 'Ann' WHERE document_id = $1 AND position = 2`,
			`UPDATE signer SET role_id = 'Bob' WHERE document_id = $1 AND position = 1`,
		},
		"swap positions": {`UPDATE signer SET position = 3 - position WHERE document_id = $1`},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPaper(t, pool)
			p.send()
			for _, change := range changes {
				p.tamper(change, p.id)
			}
			p.wantBroken(2, ReasonSigners)
		})
	}

	// A new name or address is no break: signer.changed has it.
	p := newPaper(t, pool)
	p.send()
	p.exec(`UPDATE signer SET name = 'Robert', email = 'bob@example.com' WHERE id = $1`, p.signers[1])
	p.add(EventSignerChanged, p.signers[1], nil)
	if got := p.verify(); !got.OK {
		t.Errorf("after signer.changed: %+v, want no break", got)
	}
}

func TestChain_CompletedUnsigned(t *testing.T) {
	p := newPaper(t, testutil.NewTestDB(t))
	p.send()
	p.sign(0)
	p.exec(`UPDATE document SET status = 'completed' WHERE id = $1`, p.id)
	p.add(EventDocumentCompleted, "", nil)
	p.wantBroken(6, ReasonTransition)
}

// The hashes beside the data are changed too: only the journal knows better.
func TestChain_EditValues(t *testing.T) {
	pool := testutil.NewTestDB(t)

	p := completed(t, pool)
	p.tamper(`UPDATE signer SET "values" = '{"name":"Eve"}' WHERE id = $1`, p.signers[0])
	p.wantBroken(5, ReasonValues)
	p.tamper(`UPDATE signer SET values_sha256 = sha256(convert_to("values"::text, 'UTF8')) WHERE id = $1`, p.signers[0])
	p.wantBroken(5, ReasonValues)

	p = completed(t, pool)
	p.tamper(`UPDATE signer SET "values" = NULL WHERE id = $1`, p.signers[1])
	p.wantBroken(9, ReasonValues)

	p = completed(t, pool)
	p.tamper(`UPDATE signer SET consent = replace(consent::text, '"en"', '"de"')::json WHERE id = $1`, p.signers[0])
	p.wantBroken(5, ReasonConsent)
	p.tamper(`UPDATE signer SET consent = NULL WHERE id = $1`, p.signers[0])
	p.wantBroken(5, ReasonConsent)

	p = completed(t, pool)
	p.tamper(`UPDATE document SET snapshot_sha256 = 'other' WHERE id = $1`, p.id)
	p.wantBroken(2, ReasonSnapshot)
	p.tamper(`UPDATE document SET snapshot = '{}', snapshot_sha256 = sha256('{}') WHERE id = $1`, p.id)
	p.wantBroken(2, ReasonSnapshot)
}

// The journal of another document is a chain without a fault, but not of this document.
func TestChain_CopyFromOtherDocument(t *testing.T) {
	pool := testutil.NewTestDB(t)
	p, other := completed(t, pool), completed(t, pool)

	p.tamper(`DELETE FROM document_event WHERE document_id = $1`, p.id)
	p.tamper(`
		INSERT INTO document_event (document_id, organization_id, seq, type, signer_id, at, body, prev_hash, hash)
		SELECT $1, organization_id, seq, type, signer_id, at, body, prev_hash, hash FROM document_event WHERE document_id = $2
	`, p.id, other.id)
	p.wantBroken(1, ReasonColumns)
	if got := other.verify(); !got.OK {
		t.Errorf("the other document: %+v, want no break", got)
	}
}

func TestChain_EditColumns(t *testing.T) {
	pool := testutil.NewTestDB(t)

	for name, set := range map[string]string{
		"type":         `type = 'signer.notified'`,
		"time":         `at = at - interval '1 microsecond'`,
		"signer":       `signer_id = NULL`,
		"organization": `organization_id = '` + testutil.User2.OrganizationID + `'`,
		"version":      `body = replace(body::text, '"v":2', '"v":1')::json`,
		"no event":     `body = '[]'`,
	} {
		t.Run(name, func(t *testing.T) {
			p := completed(t, pool)
			p.tamper(`UPDATE document_event SET `+set+` WHERE document_id = $1 AND seq = 5`, p.id)
			// A new hash of this event, and of the ones after it: only the content is wrong.
			for seq := 5; seq <= 10; seq++ {
				p.tamper(rehash, p.id, seq)
				p.tamper(`
					UPDATE document_event SET prev_hash = (SELECT hash FROM document_event WHERE document_id = $1 AND seq = $2)
					WHERE document_id = $1 AND seq = $2 + 1
				`, p.id, seq)
			}
			p.wantBroken(5, ReasonColumns)
		})
	}
}

// Each event is written as a link of the chain, but the process does not allow the last one.
func TestChain_ImpossibleEvent(t *testing.T) {
	pool := testutil.NewTestDB(t)

	p := completed(t, pool)
	p.add(EventSignerSigned, p.signers[0], signedData{ValuesSHA256: hexSum(answersJSON), Consent: paperConsent})
	p.wantBroken(11, ReasonTransition)

	p = completed(t, pool)
	p.add(EventSignerNotified, p.signers[0], nil)
	p.tamper(`UPDATE document_event SET type = 'signer.unknown', body = replace(body::text, 'signer.notified', 'signer.unknown')::json WHERE document_id = $1 AND seq = 11`, p.id)
	p.tamper(rehash, p.id, 11)
	p.wantBroken(11, ReasonTransition)
}

// The same signer twice has the right number of lines, and hides that another one is gone.
func TestChain_RepeatedSigner(t *testing.T) {
	c := chain{signers: map[string]chainSigner{"1": {roleID: "ann", position: 1}, "2": {roleID: "bob", position: 2}}}
	ann, bob := sentSigner{ID: "1", RoleID: "ann", Position: 1}, sentSigner{ID: "2", RoleID: "bob", Position: 2}
	if !c.hasSigners([]sentSigner{ann, bob}) || c.hasSigners([]sentSigner{ann, ann}) {
		t.Error("only a list with both signers is the right one")
	}
}

func TestHashEvent(t *testing.T) {
	const want = "c65d49300dc2d863463d373af0788206b580c324371d2699e3f2d5cbb2b0b50f" // of 32 zero bytes and the text, by hashlib of Python
	if got := hex.EncodeToString(hashEvent(make([]byte, 32), []byte(`{"v":1}`))); got != want {
		t.Errorf("hash = %s, want %s", got, want)
	}
}
