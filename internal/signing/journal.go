package signing

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
)

// entry is what a change tells the journal.
type entry struct {
	Type     string
	SignerID string    // empty if the event is not about a signer
	At       time.Time // the same as in the columns of the change
	Actor    actor
	Meta     Meta
	Data     any // sentData, signedData or what else is worth keeping. Never a token
}

// appendEvent adds an event to the journal of a document and returns it as it is stored. The
// transaction must hold the lock on the row of the document: two events at the same time would
// want the same number.
func appendEvent(ctx context.Context, tx pgx.Tx, orgID, docID string, e entry) (Event, error) {
	fail := func(err error) (Event, error) {
		return Event{}, fmt.Errorf("signing: write %s to the journal: %w", e.Type, err)
	}

	if effect, known := effects[e.Type]; !known || (effect.signerFrom != nil) != (e.SignerID != "") {
		return fail(errors.New("no such event, or a signer too much or too few"))
	}
	// The ids come back from the database: the body gets them in the form in which it is checked.
	event := Event{Type: e.Type, At: e.At.UTC().Truncate(time.Microsecond)} // as much as the column keeps
	err := tx.QueryRow(ctx, `
		SELECT d.id::text, coalesce(s.id::text, ''), coalesce(last.seq, 0) + 1, coalesce(last.hash, $4)
		FROM document d
		LEFT JOIN signer s ON s.document_id = d.id AND s.id = NULLIF($3, '')::uuid
		LEFT JOIN LATERAL (SELECT seq, hash FROM document_event WHERE document_id = d.id ORDER BY seq DESC LIMIT 1) last ON true
		WHERE d.id = $1 AND d.organization_id = $2
	`, docID, orgID, e.SignerID, make([]byte, sha256.Size)).Scan(&event.DocumentID, &event.SignerID, &event.Seq, &event.PrevHash)
	if err != nil {
		return fail(err)
	}
	if event.SignerID == "" && e.SignerID != "" {
		return fail(errors.New("the document has no such signer"))
	}

	data, err := json.Marshal(e.Data)
	if err != nil {
		return fail(err)
	}
	meta := e.Meta.Clean()
	event.Body, err = json.Marshal(body{
		Version: bodyVersion, DocumentID: event.DocumentID, Seq: event.Seq, Type: event.Type, At: event.At,
		Actor: e.Actor, SignerID: event.SignerID, IP: meta.IP, Location: meta.Location, UserAgent: meta.UserAgent, Data: data,
	})
	if err != nil {
		return fail(err)
	}
	event.Hash = hashEvent(event.PrevHash, event.Body)

	_, err = tx.Exec(ctx, `
		INSERT INTO document_event (document_id, organization_id, seq, type, signer_id, at, body, prev_hash, hash)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, $6, $7, $8, $9)
	`, event.DocumentID, orgID, event.Seq, event.Type, event.SignerID, event.At, event.Body, event.PrevHash, event.Hash)
	if err != nil {
		return fail(err)
	}
	return event, nil
}

// loadChain reads the journal of a document and what it is checked against. The database
// calculates the hashes of the form and of the answers, which can have megabytes of images.
// The error is pgx.ErrNoRows if the organization has no such document.
func loadChain(ctx context.Context, tx pgx.Tx, orgID, docID string) (chain, error) {
	c := chain{signers: map[string]chainSigner{}}
	err := tx.QueryRow(ctx, `
		SELECT d.id::text, d.status, d.snapshot_sha256, sha256(convert_to(d.snapshot::text, 'UTF8')), f.sha256
		FROM document d LEFT JOIN file f ON f.id = d.file_id
		WHERE d.id = $1 AND d.organization_id = $2
	`, docID, orgID).Scan(&c.docID, &c.status, &c.snapshot.stored, &c.snapshot.actual, &c.file)
	if err != nil {
		return chain{}, err
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, status, role_id, position, values_sha256, sha256(convert_to("values"::text, 'UTF8')), consent FROM signer WHERE document_id = $1
	`, docID)
	if err != nil {
		return chain{}, err
	}
	var id string
	var s chainSigner
	_, err = pgx.ForEachRow(rows, []any{&id, &s.status, &s.roleID, &s.position, &s.values.stored, &s.values.actual, &s.consent}, func() error {
		c.signers[id] = s
		return nil
	})
	if err != nil {
		return chain{}, err
	}

	rows, err = tx.Query(ctx, `
		SELECT seq, type, coalesce(signer_id::text, ''), at, body::text, prev_hash, hash, organization_id = $2
		FROM document_event WHERE document_id = $1 ORDER BY seq
	`, docID, orgID)
	if err != nil {
		return chain{}, err
	}
	c.events, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (chainEvent, error) {
		e := chainEvent{Event: Event{DocumentID: c.docID}}
		var text string
		err := row.Scan(&e.Seq, &e.Type, &e.SignerID, &e.At, &text, &e.PrevHash, &e.Hash, &e.sameOrg)
		e.Body = json.RawMessage(text)
		return e, err
	})
	return c, err
}

// loadActor is who sends the request. An API key has no name.
func loadActor(ctx context.Context, tx pgx.Tx, p authz.Principal) (actor, error) {
	who := actor{Kind: string(p.Kind), ID: p.UserID, KeyID: p.KeyID}
	if p.UserID == "" {
		return who, nil
	}
	err := tx.QueryRow(ctx, `SELECT concat_ws(' ', first_name, last_name), email FROM "user" WHERE id = $1`, p.UserID).Scan(&who.Name, &who.Email)
	return who, err
}
