package signing

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/queries"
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
	meta := e.Meta.clean()
	event.Body, err = json.Marshal(body{
		Version: bodyVersion, DocumentID: event.DocumentID, Seq: event.Seq, Type: event.Type, At: event.At,
		Actor: e.Actor, SignerID: event.SignerID, IP: meta.IP, UserAgent: meta.UserAgent, Data: data,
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
		SELECT id::text, status, snapshot_sha256, sha256(convert_to(snapshot::text, 'UTF8'))
		FROM document WHERE id = $1 AND organization_id = $2
	`, docID, orgID).Scan(&c.docID, &c.status, &c.snapshot.stored, &c.snapshot.actual)
	if err != nil {
		return chain{}, err
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, status, role_id, position, values_sha256, sha256(convert_to("values"::text, 'UTF8')) FROM signer WHERE document_id = $1
	`, docID)
	if err != nil {
		return chain{}, err
	}
	var id string
	var s chainSigner
	_, err = pgx.ForEachRow(rows, []any{&id, &s.status, &s.roleID, &s.position, &s.values.stored, &s.values.actual}, func() error {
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
	who := actor{Kind: string(p.Kind), ID: p.UserID}
	if p.UserID == "" {
		return who, nil
	}
	err := tx.QueryRow(ctx, `SELECT concat_ws(' ', first_name, last_name), email FROM "user" WHERE id = $1`, p.UserID).Scan(&who.Name, &who.Email)
	return who, err
}

func loadTimezone(ctx context.Context, tx pgx.Tx, orgID string) (zone string, err error) {
	err = tx.QueryRow(ctx, `SELECT timezone FROM organization WHERE id = $1`, orgID).Scan(&zone)
	return zone, err
}

// ownsPage tells whether the file is a page of a template of the organization.
func ownsPage(ctx context.Context, q queries.Querier, orgID, fileID string) (own bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT true FROM storage_attachment a JOIN template t ON t.id = a.record_id
		WHERE a.id = $1 AND a.record_type = 'Template' AND t.organization_id = $2
	`, fileID, orgID).Scan(&own)
	if errors.Is(notFound(err), errNotFound) {
		return false, nil
	}
	return own, err
}

// insertDocument stores a draft without its signers. It gives false if the id is taken or the
// organization is gone.
func insertDocument(ctx context.Context, tx pgx.Tx, d *Document, at time.Time) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO document (id, organization_id, template_id, created_by, title, message, locale, snapshot, expires_at, created_at)
		SELECT $1::uuid, id, NULLIF($3, '')::uuid, NULLIF($4, '')::uuid, $5::text, $6::text, coalesce(NULLIF($7, ''), locale),
			$8::json, $9::timestamptz, $10::timestamptz
		FROM organization WHERE id = $2 AND archived_at IS NULL
		ON CONFLICT (id) DO NOTHING
	`, d.ID, d.OrganizationID, d.TemplateID, d.CreatedBy, d.Title, d.Message, d.Locale, d.Form, d.ExpiresAt, at)
	return tag.RowsAffected() == 1, notFound(err) // an id that is no UUID
}

// updateDraft replaces the draft and deletes its signers.
func updateDraft(ctx context.Context, tx pgx.Tx, d *Document) error {
	_, err := tx.Exec(ctx, `
		UPDATE document SET template_id = NULLIF($3, '')::uuid, title = $4, message = $5,
			locale = coalesce(NULLIF($6, ''), organization.locale), snapshot = $7, expires_at = $8
		FROM organization WHERE document.id = $1 AND organization.id = document.organization_id AND organization.id = $2
	`, d.ID, d.OrganizationID, d.TemplateID, d.Title, d.Message, d.Locale, d.Form, d.ExpiresAt)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM signer WHERE document_id = $1`, d.ID)
	return err
}

func insertSigners(ctx context.Context, tx pgx.Tx, docID string, signers []Signer) error {
	for _, s := range signers {
		_, err := tx.Exec(ctx, `
			INSERT INTO signer (document_id, role_id, position, name, email, phone, delivery) VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, docID, s.RoleID, s.Position, s.Name, s.Email, s.Phone, s.Delivery)
		if err != nil {
			return err
		}
	}
	return nil
}

func markSent(ctx context.Context, tx pgx.Tx, docID string, snapshot, hash []byte, at time.Time) error {
	_, err := tx.Exec(ctx, `
		UPDATE document SET status = 'sent', snapshot = $2, snapshot_sha256 = $3, sent_at = $4 WHERE id = $1
	`, docID, snapshot, hash, at)
	return err
}

// markInvited also clears what a person who had this place before has left.
func markInvited(ctx context.Context, tx pgx.Tx, signerID string, at time.Time) error {
	_, err := tx.Exec(ctx, `
		UPDATE signer SET status = 'invited', invited_at = $2, opened_at = NULL, ip = '', user_agent = '', location = '' WHERE id = $1
	`, signerID, at)
	return err
}

// setToken stores the hash of the token with this version and returns the token.
func setToken(ctx context.Context, tx pgx.Tx, signerID string, version int) (string, error) {
	token := signerToken(signerID, version)
	_, err := tx.Exec(ctx, `UPDATE signer SET token_version = $2, token_hash = $3 WHERE id = $1`, signerID, version, hashToken(token))
	return token, err
}

// markOpened also keeps where the signer was: the columns have the last action, the journal has all.
func markOpened(ctx context.Context, tx pgx.Tx, e entry) error {
	meta := e.Meta.clean()
	_, err := tx.Exec(ctx, `
		UPDATE signer SET status = 'opened', opened_at = $2, ip = $3, user_agent = $4, location = $5 WHERE id = $1
	`, e.SignerID, e.At, meta.IP, meta.UserAgent, meta.Location)
	return err
}

func markSigned(ctx context.Context, tx pgx.Tx, values, hash []byte, consent acceptedConsent, e entry) error {
	meta := e.Meta.clean()
	_, err := tx.Exec(ctx, `
		UPDATE signer SET status = 'signed', signed_at = $2, ip = $3, user_agent = $4, location = $5,
			"values" = $6, values_sha256 = $7, consent = $8
		WHERE id = $1
	`, e.SignerID, e.At, meta.IP, meta.UserAgent, meta.Location, values, hash, consent)
	return err
}

func markDeclined(ctx context.Context, tx pgx.Tx, reason string, e entry) error {
	meta := e.Meta.clean()
	_, err := tx.Exec(ctx, `
		UPDATE signer SET status = 'declined', declined_at = $2, ip = $3, user_agent = $4, location = $5, decline_reason = $6 WHERE id = $1
	`, e.SignerID, e.At, meta.IP, meta.UserAgent, meta.Location, reason)
	return err
}

func markFinished(ctx context.Context, tx pgx.Tx, docID, status string, at time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE document SET status = $2, finished_at = $3 WHERE id = $1`, docID, status, at)
	return err
}

func saveContact(ctx context.Context, tx pgx.Tx, signerID string, c contact) error {
	_, err := tx.Exec(ctx, `UPDATE signer SET name = $2, email = $3 WHERE id = $1`, signerID, c.Name, c.Email)
	return err
}

// replaceSigner stores another contact and deletes the answers. The phone number stays only if the
// contact is the same.
func replaceSigner(ctx context.Context, tx pgx.Tx, signerID string, c contact) error {
	_, err := tx.Exec(ctx, `
		UPDATE signer SET name = $2, email = $3, "values" = NULL, phone = CASE WHEN name = $2 AND email = $3 THEN phone ELSE '' END WHERE id = $1
	`, signerID, c.Name, c.Email)
	return err
}

func saveDraft(ctx context.Context, tx pgx.Tx, signerID string, values map[string]any) error {
	_, err := tx.Exec(ctx, `UPDATE signer SET "values" = $2 WHERE id = $1`, signerID, values)
	return err
}

// askedAfter tells whether the signer was invited or reminded after this time.
func askedAfter(ctx context.Context, tx pgx.Tx, signerID, docID string, at time.Time) (asked bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM document_event
			WHERE document_id = $1 AND signer_id = $2 AND type IN ('signer.invited', 'signer.reminded') AND at > $3)
	`, docID, signerID, at).Scan(&asked)
	return asked, err
}

// loadAnswers reads the answers of the other signers who have signed, all in one map, and what the
// signer has stored: a draft or the signed answers.
func loadAnswers(ctx context.Context, q queries.Querier, docID, signerID string) (others, own map[string]any, err error) {
	rows, err := q.Query(ctx, `
		SELECT id = $2, "values" FROM signer WHERE document_id = $1 AND (id = $2 OR status = 'signed')
	`, docID, signerID)
	if err != nil {
		return nil, nil, err
	}
	stored, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		Own    bool
		Values map[string]any
	}])
	others = map[string]any{}
	for _, row := range stored {
		if row.Own {
			own = row.Values
		} else {
			maps.Copy(others, row.Values)
		}
	}
	return others, own, err
}
