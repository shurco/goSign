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

// DocumentFields is what every answer about a document has, in the list and alone.
type DocumentFields struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Message    string     `json:"message"`
	Locale     string     `json:"locale"`
	Status     string     `json:"status"`
	Sealed     bool       `json:"sealed"`      // the finished file is there
	TemplateID *string    `json:"template_id"` // null for a document with its own form
	ExpiresAt  *time.Time `json:"expires_at"`
	// ReminderDays are the days after an invitation for an automatic reminder, empty for none.
	ReminderDays []int          `json:"reminder_days"`
	SentAt       *time.Time     `json:"sent_at"`
	FinishedAt   *time.Time     `json:"finished_at"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	ExternalID   string         `json:"external_id"`
	Metadata     map[string]any `json:"metadata"`
}

// SignerFields is what every answer about a signer has. A link to sign is never part of it.
type SignerFields struct {
	ID            string     `json:"id"`
	RoleID        string     `json:"role_id"`
	Position      int        `json:"position"`
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	Phone         string     `json:"phone"`
	Delivery      string     `json:"delivery"`
	State         string     `json:"state"`
	InvitedAt     *time.Time `json:"invited_at"`
	OpenedAt      *time.Time `json:"opened_at"`
	SignedAt      *time.Time `json:"signed_at"`
	DeclinedAt    *time.Time `json:"declined_at"`
	DeclineReason string     `json:"decline_reason"`
	IP            string     `json:"ip"` // of the last thing they did, with the place
	Location      string     `json:"location"`
}

// DocumentRow is a document in the list, without its form.
type DocumentRow struct {
	DocumentFields
	LastEvent *LastEvent       `json:"last_event"`
	Signers   []DocumentSigner `json:"signers"` // in the order of signing
}

// LastEvent is the newest line of the journal of a document.
type LastEvent struct {
	Type     string    `json:"type"`
	At       time.Time `json:"at"`
	SignerID *string   `json:"signer_id"` // null if the event is not about a signer
}

// DocumentSigner is a signer in the list of documents.
type DocumentSigner struct {
	SignerFields
	IsMe bool `json:"is_me"`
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

// DocumentFilter chooses the documents of a list. Every empty field leaves all of them in.
type DocumentFilter struct {
	Group        string // mine, others, draft or archive
	Search       string // a part of the title, or of the name or the address of a signer
	Status       string
	ExternalID   string // the whole text
	TemplateID   string // a UUID
	CreatedAfter *time.Time
	After        Cursor
	Limit        int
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
	// ponytail: external_id is looked up among the documents of the organization. A partial index on
	// (organization_id, external_id) if one has hundreds of thousands.
	rows, err := q.Query(ctx, `
		WITH page AS (
			SELECT d.id, d.title, d.message, d.locale, d.status, d.file_id, d.template_id, d.expires_at, d.reminder_days,
				d.sent_at, d.finished_at, d.created_at, d.updated_at, d.external_id, d.metadata
			FROM document d
			WHERE d.organization_id = $1 AND `+documentGroups[f.Group]+`
				AND (strpos(lower(d.title), lower($3)) > 0 OR EXISTS (
					SELECT 1 FROM signer s
					WHERE s.document_id = d.id AND (strpos(lower(s.name), lower($3)) > 0 OR strpos(lower(s.email), lower($3)) > 0)))
				AND d.created_at <= $4 AND (d.created_at < $4 OR d.id > $5)
				AND ($7::text = '' OR d.status = $7) AND ($8::text = '' OR d.external_id = $8)
				AND ($9::text = '' OR d.template_id = NULLIF($9, '')::uuid) AND ($10::timestamptz IS NULL OR d.created_at > $10)
			ORDER BY d.created_at DESC, d.id
			LIMIT $6
		)
		SELECT page.id::text, page.title, page.message, page.locale, page.status, page.file_id IS NOT NULL, page.template_id::text,
			page.expires_at, page.reminder_days, page.sent_at, page.finished_at, page.created_at, page.updated_at,
			page.external_id, page.metadata,
			(SELECT json_build_object('type', e.type, 'at', e.at, 'signer_id', e.signer_id)
			 FROM document_event e WHERE e.document_id = page.id ORDER BY e.seq DESC LIMIT 1),
			(SELECT coalesce(json_agg(json_build_object('id', s.id, 'role_id', s.role_id, 'position', s.position, 'name', s.name,
				'email', s.email, 'phone', s.phone, 'delivery', s.delivery, 'state', s.status, 'invited_at', s.invited_at,
				'opened_at', s.opened_at, 'signed_at', s.signed_at, 'declined_at', s.declined_at,
				'decline_reason', s.decline_reason, 'ip', s.ip, 'location', s.location, 'is_me', coalesce(`+isUserSQL+`, false))
			 ORDER BY s.position, s.role_id), '[]') FROM signer s WHERE s.document_id = page.id)
		FROM page
		ORDER BY page.created_at DESC, page.id
	`, orgID, userID, f.Search, f.After.At, f.After.ID, f.Limit+1, f.Status, f.ExternalID, f.TemplateID, f.CreatedAfter)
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
			SELECT id, status FROM document WHERE organization_id = $1 AND sent_at IS NOT NULL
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
