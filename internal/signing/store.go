package signing

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
)

func loadTimezone(ctx context.Context, tx pgx.Tx, orgID string) (zone string, err error) {
	err = tx.QueryRow(ctx, `SELECT timezone FROM organization WHERE id = $1`, orgID).Scan(&zone)
	return zone, err
}

// insertDocument stores a draft without its signers. It gives false if the id is taken or the
// organization is gone.
func insertDocument(ctx context.Context, tx pgx.Tx, d *Document, at time.Time) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO document (id, organization_id, template_id, created_by, title, message, locale, snapshot, expires_at, created_at,
			external_id, metadata, reminder_days)
		SELECT $1::uuid, id, NULLIF($3, '')::uuid, NULLIF($4, '')::uuid, $5::text, $6::text, coalesce(NULLIF($7, ''), locale),
			$8::json, $9::timestamptz, $10::timestamptz, $11::text, $12::jsonb, $13::int[]
		FROM organization WHERE id = $2 AND archived_at IS NULL
		ON CONFLICT (id) DO NOTHING
	`, d.ID, d.OrganizationID, d.TemplateID, d.CreatedBy, d.Title, d.Message, d.Locale, d.Form, d.ExpiresAt, at,
		d.ExternalID, d.Metadata, d.ReminderDays)
	return tag.RowsAffected() == 1, err
}

// updateDraft replaces the draft and deletes its signers.
func updateDraft(ctx context.Context, tx pgx.Tx, d *Document) error {
	_, err := tx.Exec(ctx, `
		UPDATE document SET template_id = NULLIF($3, '')::uuid, title = $4, message = $5,
			locale = coalesce(NULLIF($6, ''), organization.locale), snapshot = $7, expires_at = $8,
			reminder_days = $9, external_id = $10, metadata = $11
		FROM organization WHERE document.id = $1 AND organization.id = document.organization_id AND organization.id = $2
	`, d.ID, d.OrganizationID, d.TemplateID, d.Title, d.Message, d.Locale, d.Form, d.ExpiresAt, d.ReminderDays,
		d.ExternalID, d.Metadata)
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

func updateTerms(ctx context.Context, tx pgx.Tx, d *Document) error {
	_, err := tx.Exec(ctx, `
		UPDATE document SET expires_at = $2, reminder_days = $3, external_id = $4, metadata = $5 WHERE id = $1
	`, d.ID, d.ExpiresAt, d.ReminderDays, d.ExternalID, d.Metadata)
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
	meta := e.Meta.Clean()
	_, err := tx.Exec(ctx, `
		UPDATE signer SET status = 'opened', opened_at = $2, ip = $3, user_agent = $4, location = $5 WHERE id = $1
	`, e.SignerID, e.At, meta.IP, meta.UserAgent, meta.Location)
	return err
}

func markSigned(ctx context.Context, tx pgx.Tx, values, hash []byte, consent acceptedConsent, e entry) error {
	meta := e.Meta.Clean()
	_, err := tx.Exec(ctx, `
		UPDATE signer SET status = 'signed', signed_at = $2, ip = $3, user_agent = $4, location = $5,
			"values" = $6, values_sha256 = $7, consent = $8
		WHERE id = $1
	`, e.SignerID, e.At, meta.IP, meta.UserAgent, meta.Location, values, hash, consent)
	return err
}

func markDeclined(ctx context.Context, tx pgx.Tx, reason string, e entry) error {
	meta := e.Meta.Clean()
	_, err := tx.Exec(ctx, `
		UPDATE signer SET status = 'declined', declined_at = $2, ip = $3, user_agent = $4, location = $5, decline_reason = $6 WHERE id = $1
	`, e.SignerID, e.At, meta.IP, meta.UserAgent, meta.Location, reason)
	return err
}

func markFinished(ctx context.Context, tx pgx.Tx, docID, status string, at time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE document SET status = $2, finished_at = $3 WHERE id = $1`, docID, status, at)
	return err
}

// markSealed gives the document its finished file. It gives false if the document has one.
func markSealed(ctx context.Context, tx pgx.Tx, docID, fileID string) (bool, error) {
	tag, err := tx.Exec(ctx, `UPDATE document SET file_id = $2 WHERE id = $1 AND file_id IS NULL`, docID, fileID)
	return tag.RowsAffected() == 1, err
}

// isSealing tells whether a job that makes the finished file waits or runs.
func isSealing(ctx context.Context, q queries.Querier, docID string) (open bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM job WHERE kind = $1 AND payload->>'document_id' = $2 AND status IN ('queued', 'running'))
	`, jobs.KindDocumentSeal, docID).Scan(&open)
	return open, err
}

// hurrySeal ends the pause of the job that makes the finished file and gives it all attempts again, as if it were
// new. It gives false if no job waits. A job that is due already keeps its turn.
func hurrySeal(ctx context.Context, tx pgx.Tx, docID string) (bool, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE job SET run_at = least(run_at, $3), attempts = 0 WHERE kind = $1 AND payload->>'document_id' = $2 AND status = 'queued'
	`, jobs.KindDocumentSeal, docID, time.Now())
	return tag.RowsAffected() > 0, err
}

// hasGivenUp tells whether the journal says that there is no finished file, and nobody has asked again since.
func hasGivenUp(ctx context.Context, q queries.Querier, docID string) (failed bool, err error) {
	err = q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM document_event WHERE document_id = $1 AND type = $2)`,
		docID, EventDocumentSealFailed).Scan(&failed)
	if err != nil || !failed {
		return false, err
	}
	open, err := isSealing(ctx, q, docID)
	return !open, err
}

// lostFiles returns the completed documents without a file that have neither a job to make it nor an event
// that says why there is none. An event counts if it is later than the last start of a job: somebody may
// have asked again after it. With an id it looks only at this document.
//
// ponytail: reads all rows of document. A partial index if there are millions of them.
func lostFiles(ctx context.Context, q queries.Querier, docID string) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT d.id::text
		FROM document d CROSS JOIN LATERAL (
			SELECT coalesce(bool_or(status IN ('queued', 'running')), false) AS open, coalesce(max(run_at), '-infinity') AS last
			FROM job WHERE kind = $1 AND payload->>'document_id' = d.id::text
		) seal
		WHERE d.status = 'completed' AND d.file_id IS NULL AND ($2 = '' OR d.id::text = $2) AND NOT seal.open
			AND NOT EXISTS (SELECT 1 FROM document_event WHERE document_id = d.id AND type = $3 AND at >= seal.last)
	`, jobs.KindDocumentSeal, docID, EventDocumentSealFailed)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// saveContact stores what the signer has typed. Who gives an address of their own gets emails from then on,
// if the server can send them: else the sender has to see that the link is still theirs to pass on.
func saveContact(ctx context.Context, tx pgx.Tx, signerID string, c contact, canMail bool) error {
	_, err := tx.Exec(ctx, `
		UPDATE signer SET name = $2, email = $3, delivery = CASE WHEN email = $3 OR NOT $4 THEN delivery ELSE 'email' END WHERE id = $1
	`, signerID, c.Name, c.Email, canMail)
	return err
}

// replaceSigner stores another contact and deletes the answers. Without a phone number the old one
// stays only if the contact is the same.
func replaceSigner(ctx context.Context, tx pgx.Tx, signerID string, c contact, phone string) error {
	_, err := tx.Exec(ctx, `
		UPDATE signer SET name = $2, email = $3, "values" = NULL,
			phone = CASE WHEN $4 <> '' THEN $4 WHEN name = $2 AND email = $3 THEN phone ELSE '' END
		WHERE id = $1
	`, signerID, c.Name, c.Email, phone)
	return err
}

func saveDraft(ctx context.Context, tx pgx.Tx, signerID string, values map[string]any) error {
	_, err := tx.Exec(ctx, `UPDATE signer SET "values" = $2 WHERE id = $1`, signerID, values)
	return err
}

// askedAfter tells whether the signer was invited or reminded after this time. A signer who types an
// address is invited too, and only signer.changed says so.
func askedAfter(ctx context.Context, tx pgx.Tx, signerID, docID string, at time.Time) (asked bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM document_event
			WHERE document_id = $1 AND signer_id = $2 AND type IN ('signer.invited', 'signer.changed', 'signer.reminded') AND at > $3)
	`, docID, signerID, at).Scan(&asked)
	return asked, err
}

// isOutdated tells whether another invitation has gone out after the event that asked for this message. A change
// of the name alone sends none.
func isOutdated(ctx context.Context, tx pgx.Tx, p jobs.SigningNotify) (outdated bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM document_event
			WHERE document_id = $1 AND signer_id = $2 AND seq > $3 AND (type = 'signer.invited'
				OR type = 'signer.changed' AND body -> 'data' -> 'old' ->> 'email' <> body -> 'data' -> 'new' ->> 'email'))
	`, p.DocumentID, p.SignerID, p.Event).Scan(&outdated)
	return outdated, err
}

// loadOthers reads the answers of the other signers who have signed, all in one map. Without an id it
// reads those of all.
func loadOthers(ctx context.Context, q queries.Querier, docID, signerID string) (map[string]any, error) {
	rows, err := q.Query(ctx, `SELECT "values" FROM signer WHERE document_id = $1 AND id IS DISTINCT FROM NULLIF($2, '')::uuid AND status = 'signed'`, docID, signerID)
	if err != nil {
		return nil, err
	}
	stored, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
	others := map[string]any{}
	for _, values := range stored {
		maps.Copy(others, values)
	}
	return others, err
}

// loadDraft reads what the signer has saved so far, nil if there is nothing.
func loadDraft(ctx context.Context, q queries.Querier, signerID string) (draft map[string]any, err error) {
	err = q.QueryRow(ctx, `SELECT "values" FROM signer WHERE id = $1`, signerID).Scan(&draft)
	return draft, err
}

// freezeBrand reads the brand for the journal of a completed document. The lock keeps the row until
// the end of the transaction: who takes the logo away waits, then sees the event that needs the file.
func freezeBrand(ctx context.Context, tx pgx.Tx, orgID string) (b Brand, err error) {
	err = tx.QueryRow(ctx, `
		SELECT coalesce(name, ''), coalesce(color, ''), coalesce(logo_file_id::text, '') FROM brand WHERE organization_id = $1 FOR SHARE
	`, orgID).Scan(&b.Name, &b.Color, &b.LogoFileID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Brand{}, err
	}
	// A query of its own: it sees a file that was added while the lock was waited for.
	if b.LogoFileID != "" {
		err = tx.QueryRow(ctx, `SELECT encode(sha256, 'hex') FROM file WHERE id = $1 AND organization_id = $2`,
			b.LogoFileID, orgID).Scan(&b.LogoSHA256)
		if err != nil {
			return Brand{}, err
		}
	}
	if b.Name == "" {
		err = tx.QueryRow(ctx, `SELECT name FROM organization WHERE id = $1`, orgID).Scan(&b.Name)
		return b, err
	}
	return b, nil
}
