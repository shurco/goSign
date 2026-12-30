package queries

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DocumentQueries reads the documents of an organization for its members. It never reads a token or
// an answer of a signer. Only internal/signing changes documents.
type DocumentQueries struct {
	*pgxpool.Pool
}

// DocumentRow is a document in the list.
type DocumentRow struct {
	ID         string           `json:"id"`
	Title      string           `json:"title"`
	Status     string           `json:"status"`
	TemplateID *string          `json:"template_id"` // null for a document with its own form
	ExpiresAt  *time.Time       `json:"expires_at"`
	CreatedAt  time.Time        `json:"created_at"`
	LastEvent  *LastEvent       `json:"last_event"`
	Signers    []DocumentSigner `json:"signers"` // in the order of signing
}

// LastEvent is the newest line of the journal of a document.
type LastEvent struct {
	Type     string    `json:"type"`
	At       time.Time `json:"at"`
	SignerID *string   `json:"signer_id"` // null if the event is not about a signer
}

// DocumentSigner is a signer in the list of documents.
type DocumentSigner struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	IsMe  bool   `json:"is_me"`
}

// DocumentCounts is how many documents each group of the organization has.
type DocumentCounts struct {
	Mine    int `json:"mine"`
	Others  int `json:"others"`
	Draft   int `json:"draft"`
	Archive int `json:"archive"`
}

const (
	// isUserSQL is true if the signer s has the address of the user in $2, which is empty for an API key.
	// An address that the user has not confirmed can belong to somebody else.
	isUserSQL = `lower(s.email) = (SELECT lower(email) FROM "user" WHERE id = NULLIF($2, '')::uuid AND email_verified)`

	// waitForUserSQL are the documents where it is the turn of the user: only the signers of the current
	// group are invited.
	waitForUserSQL = `(SELECT s.document_id FROM signer s WHERE s.status IN ('invited', 'opened') AND ` + isUserSQL + `)`

	mineSQL    = `d.status = 'sent' AND d.id IN ` + waitForUserSQL
	othersSQL  = `d.status = 'sent' AND d.id NOT IN ` + waitForUserSQL
	draftSQL   = `d.status = 'draft'`
	archiveSQL = `d.status IN ('completed', 'declined', 'expired', 'voided')`
)

var documentGroups = map[string]string{"": "true", "mine": mineSQL, "others": othersSQL, "draft": draftSQL, "archive": archiveSQL}

// DocumentFilter chooses the documents of a list. An empty Group has all of them, an empty Search too.
type DocumentFilter struct {
	Group  string // mine, others, draft or archive
	Search string // a part of the title, or of the name or the address of a signer
	After  Cursor
	Limit  int
}

// IsDocumentGroup tells whether a list can be asked for this group.
func IsDocumentGroup(name string) bool {
	_, known := documentGroups[name]
	return known
}

// Documents returns a part of the documents, the newest first, and the cursor of the next part.
func (q *DocumentQueries) Documents(ctx context.Context, orgID, userID string, f DocumentFilter) ([]DocumentRow, string, error) {
	// The page is cut before the signers and the events are read, or a large organization waits for all of them.
	// strpos and not LIKE, where %, _ and \ of the user have a meaning of their own.
	rows, err := q.Query(ctx, `
		WITH page AS (
			SELECT d.id, d.title, d.status, d.template_id, d.expires_at, d.created_at
			FROM document d
			WHERE d.organization_id = $1 AND `+documentGroups[f.Group]+`
				AND (strpos(lower(d.title), lower($3)) > 0 OR EXISTS (
					SELECT 1 FROM signer s
					WHERE s.document_id = d.id AND (strpos(lower(s.name), lower($3)) > 0 OR strpos(lower(s.email), lower($3)) > 0)))
				AND d.created_at <= $4 AND (d.created_at < $4 OR d.id > $5)
			ORDER BY d.created_at DESC, d.id
			LIMIT $6
		)
		SELECT page.id::text, page.title, page.status, page.template_id::text, page.expires_at, page.created_at,
			(SELECT json_build_object('type', e.type, 'at', e.at, 'signer_id', e.signer_id)
			 FROM document_event e WHERE e.document_id = page.id ORDER BY e.seq DESC LIMIT 1),
			(SELECT coalesce(json_agg(json_build_object('id', s.id, 'name', s.name, 'state', s.status, 'is_me', coalesce(`+isUserSQL+`, false))
			 ORDER BY s.position, s.role_id), '[]') FROM signer s WHERE s.document_id = page.id)
		FROM page
		ORDER BY page.created_at DESC, page.id
	`, orgID, userID, f.Search, f.After.At, f.After.ID, f.Limit+1)
	if err != nil {
		return nil, "", err
	}
	documents, err := pgx.CollectRows(rows, pgx.RowToStructByPos[DocumentRow])
	if err != nil {
		return nil, "", err
	}
	page, next := cut(documents, f.Limit, func(d DocumentRow) Cursor { return Cursor{At: d.CreatedAt, ID: d.ID} })
	return page, next, nil
}

// PageOfSent returns the ids of the documents that are no drafts, the newest first. Only the old list of
// the web app has pages with numbers.
func (q *DocumentQueries) PageOfSent(ctx context.Context, orgID string, limit, offset int) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT id::text FROM document WHERE organization_id = $1 AND status <> 'draft' ORDER BY created_at DESC, id LIMIT $2 OFFSET $3
	`, orgID, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// CountDocuments counts all documents of the organization by group, whatever a list searches for.
func (q *DocumentQueries) CountDocuments(ctx context.Context, orgID, userID string) (DocumentCounts, error) {
	rows, err := q.Query(ctx, `
		SELECT count(*) FILTER (WHERE `+mineSQL+`), count(*) FILTER (WHERE `+othersSQL+`),
			count(*) FILTER (WHERE `+draftSQL+`), count(*) FILTER (WHERE `+archiveSQL+`)
		FROM document d WHERE d.organization_id = $1
	`, orgID, userID)
	if err != nil {
		return DocumentCounts{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[DocumentCounts])
}

// DocumentStats are the numbers of the dashboard. A document counts from the moment it is sent.
type DocumentStats struct {
	Total      int `json:"total_submissions"`
	Pending    int `json:"pending_submissions"`     // sent, and nobody has opened it
	InProgress int `json:"in_progress_submissions"` // sent, and somebody has opened or signed it
	Completed  int `json:"completed_submissions"`
	Templates  int `json:"total_templates"`
	Signers    int `json:"total_submitters"`
}

// Stats returns the numbers of the organization.
func (q *DocumentQueries) Stats(ctx context.Context, orgID string) (DocumentStats, error) {
	rows, err := q.Query(ctx, `
		WITH own AS (
			SELECT id, status FROM document WHERE organization_id = $1 AND status <> 'draft'
		), signers AS (
			SELECT own.id, own.status = 'sent' AND s.status IN ('opened', 'signed') AS active
			FROM own JOIN signer s ON s.document_id = own.id
		), numbers AS (
			SELECT count(*) AS total, count(*) FILTER (WHERE status = 'sent') AS sent, count(*) FILTER (WHERE status = 'completed') AS completed,
				(SELECT count(DISTINCT id) FROM signers WHERE active) AS in_progress
			FROM own
		)
		SELECT total, sent - in_progress, in_progress, completed,
			(SELECT count(*) FROM template WHERE organization_id = $1 AND archived_at IS NULL),
			(SELECT count(*) FROM signers)
		FROM numbers
	`, orgID)
	if err != nil {
		return DocumentStats{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[DocumentStats])
}
