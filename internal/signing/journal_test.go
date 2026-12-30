package signing

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/testutil"
)

func TestAppendEvent_Stored(t *testing.T) {
	p := newPaper(t, testutil.NewTestDB(t))
	p.send()

	written, err := p.append(entry{
		Type: EventSignerOpened, SignerID: p.signers[0], At: p.at,
		Actor: actor{Kind: actorSigner, ID: p.signers[0], Name: "Ann", Email: "ann@example.com"},
		Meta:  Meta{IP: "192.0.2.1", UserAgent: "Bro\x00wser\xff" + strings.Repeat("я", maxMeta)},
		Data:  map[string]string{"note": "<b>"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// The time is in UTC and has the microseconds that the column can keep. The header has lost
	// what PostgreSQL refuses, and its end: the limit is in the middle of a letter.
	want := `{"v":1,"document_id":"` + p.id + `","seq":4,"type":"signer.opened","at":"2026-12-29T22:30:03.123456Z",` +
		`"actor":{"kind":"signer","id":"` + p.signers[0] + `","name":"Ann","email":"ann@example.com"},"signer_id":"` + p.signers[0] + `",` +
		`"ip":"192.0.2.1","ua":"Browser` + strings.Repeat("я", (maxMeta-len("Browser"))/2) + `","data":{"note":"\u003cb\u003e"}}`
	if got := p.text(`SELECT body::text FROM document_event WHERE document_id = $1 AND seq = 4`, p.id); got != want || string(written.Body) != want {
		t.Errorf("body = %s\nreturned %s\nwant %s", got, written.Body, want)
	}

	var prev, hash []byte
	var at time.Time
	if err := p.pool.QueryRow(t.Context(), `SELECT prev_hash, hash, at FROM document_event WHERE document_id = $1 AND seq = 4`, p.id).Scan(&prev, &hash, &at); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(hash, hashEvent(prev, []byte(want))) || !bytes.Equal(hash, written.Hash) || !bytes.Equal(prev, written.PrevHash) {
		t.Errorf("hashes = %x, %x, returned %x, %x", prev, hash, written.PrevHash, written.Hash)
	}
	if !at.Equal(written.At) || written.Seq != 4 || written.DocumentID != p.id || written.SignerID != p.signers[0] {
		t.Errorf("returned %+v, stored at %s", written, at)
	}
	first := p.text(`SELECT encode(prev_hash, 'hex') FROM document_event WHERE document_id = $1 AND seq = 1`, p.id)
	if first != strings.Repeat("0", 64) {
		t.Errorf("prev_hash of the first event = %s, want zeros", first)
	}
}

// A wrong id must not get into a journal that nobody can correct.
func TestAppendEvent_ForeignIDs(t *testing.T) {
	pool := testutil.NewTestDB(t)
	p, other := newPaper(t, pool), newPaper(t, pool)

	if _, err := p.append(entry{Type: EventSignerOpened, SignerID: other.signers[0], At: p.at, Actor: sender}); err == nil {
		t.Error("an event has the signer of another document")
	}
	for name, e := range map[string]entry{
		"unknown event": {Type: "signer.unknown", SignerID: p.signers[0]}, "event without a signer": {Type: EventSignerOpened},
		"document event with a signer": {Type: EventDocumentVoided, SignerID: p.signers[0]},
	} {
		e.At, e.Actor = p.at, sender
		if _, err := p.append(e); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		_, err := appendEvent(t.Context(), tx, testutil.User2.OrganizationID, p.id, entry{Type: EventDocumentVoided, At: p.at, Actor: sender})
		return err
	})
	if err == nil {
		t.Error("another organization writes into the journal")
	}
	if got := p.text(`SELECT count(*)::text FROM document_event`); got != "2" {
		t.Errorf("%s events, want the 2 of the creation", got)
	}
}

// The case of an id in the address of a request does not get into the body: the check compares it.
func TestAppendEvent_UpperCaseIDs(t *testing.T) {
	p := newPaper(t, testutil.NewTestDB(t))
	p.send()
	lower := p.signers[0]

	p.id, p.signers[0] = strings.ToUpper(p.id), strings.ToUpper(lower)
	event := p.add(EventSignerOpened, p.signers[0], nil)
	p.exec(`UPDATE signer SET status = 'opened' WHERE id = $1`, lower)

	var written body
	if err := json.Unmarshal(event.Body, &written); err != nil || written.SignerID != lower {
		t.Errorf("signer in the body = %q, %v, want %q", written.SignerID, err, lower)
	}
	if got := p.verify(); !got.OK {
		t.Errorf("report = %+v, want no break", got)
	}
}
