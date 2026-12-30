package signing

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/queries"
)

func loadTimezone(ctx context.Context, tx pgx.Tx, orgID string) (zone string, err error) {
	err = tx.QueryRow(ctx, `SELECT timezone FROM organization WHERE id = $1`, orgID).Scan(&zone)
	return zone, err
}

// ownsPage tells whether the file is a page of a template of the organization. A page without a
// preview has no attachment, only its place in the template, which nobody can fill with a foreign file.
func ownsPage(ctx context.Context, q queries.Querier, orgID, fileID string) (own bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM storage_attachment a JOIN template t ON t.id = a.record_id
			WHERE a.id = $1::uuid AND a.record_type = 'Template' AND t.organization_id = $2
		) OR EXISTS (
			SELECT 1 FROM template
			WHERE organization_id = $2 AND schema @> jsonb_build_array(jsonb_build_object('attachment_id', $1::uuid::text))
		)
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
	return tag.RowsAffected() == 1, err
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

// saveContact stores what the signer has typed. Who gives an address of their own gets emails from then on.
func saveContact(ctx context.Context, tx pgx.Tx, signerID string, c contact) error {
	_, err := tx.Exec(ctx, `
		UPDATE signer SET name = $2, email = $3, delivery = CASE WHEN email = $3 THEN delivery ELSE 'email' END WHERE id = $1
	`, signerID, c.Name, c.Email)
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

// askedAfter tells whether the signer was invited or reminded after this time. A signer who types an
// address is invited too, and only signer.changed says so.
func askedAfter(ctx context.Context, tx pgx.Tx, signerID, docID string, at time.Time) (asked bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM document_event
			WHERE document_id = $1 AND signer_id = $2 AND type IN ('signer.invited', 'signer.changed', 'signer.reminded') AND at > $3)
	`, docID, signerID, at).Scan(&asked)
	return asked, err
}

// isOutdated tells whether another invitation has gone out after the event that asked for this message.
func isOutdated(ctx context.Context, tx pgx.Tx, p jobs.SigningNotify) (outdated bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM document_event
			WHERE document_id = $1 AND signer_id = $2 AND type IN ('signer.invited', 'signer.changed') AND seq > $3)
	`, p.DocumentID, p.SignerID, p.Event).Scan(&outdated)
	return outdated, err
}

// loadOthers reads the answers of the other signers who have signed, all in one map.
func loadOthers(ctx context.Context, q queries.Querier, docID, signerID string) (map[string]any, error) {
	rows, err := q.Query(ctx, `SELECT "values" FROM signer WHERE document_id = $1 AND id <> $2 AND status = 'signed'`, docID, signerID)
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
