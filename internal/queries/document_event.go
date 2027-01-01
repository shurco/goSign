package queries

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
)

// Cursor is the last row of a part of a list. The next part begins after it.
type Cursor struct {
	At  time.Time
	ID  string // of a document
	Seq int    // of an event of the document
}

// firstPage is before every row.
var firstPage = Cursor{At: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), ID: uuid.UUID{}.String()}

// ErrCursor is the error for a text that is not a cursor.
var ErrCursor = errors.New("queries: invalid cursor")

// ParseCursor reads the text of a cursor from a client. An empty one is the beginning of the list.
func ParseCursor(text string) (Cursor, error) {
	if text == "" {
		return firstPage, nil
	}
	parts := strings.Split(text, "_")
	if len(parts) != 3 {
		return Cursor{}, ErrCursor
	}
	micros, atErr := strconv.ParseInt(parts[0], 10, 64)
	id, idErr := uuid.Parse(parts[1])
	seq, seqErr := strconv.ParseInt(parts[2], 10, 32)
	if atErr != nil || idErr != nil || seqErr != nil || micros < 0 || micros > firstPage.At.UnixMicro() {
		return Cursor{}, ErrCursor
	}
	return Cursor{At: time.UnixMicro(micros), ID: id.String(), Seq: int(seq)}, nil
}

func (c Cursor) text() string { return fmt.Sprintf("%d_%s_%d", c.At.UnixMicro(), c.ID, c.Seq) }

// cut takes the one row too many off a part of a list. If there is one, the list goes on after the
// last row that is left.
func cut[T any](rows []T, limit int, place func(T) Cursor) ([]T, string) {
	if len(rows) <= limit {
		return rows, ""
	}
	return rows[:limit], place(rows[limit-1]).text()
}

// FeedEvent is an event of any document of the organization.
type FeedEvent struct {
	DocumentID string
	Seq        int
	Type       string
	At         time.Time // UTC
	Title      string    // of the document
	SignerName string    // of an event of a signer, can be empty
	IP         string
	Location   string // where a signer signed or declined
	Reason     string // of a refusal
}

// Feed returns a part of the events of these types, the newest first, and the cursor of the next part.
func (q *DocumentQueries) Feed(ctx context.Context, orgID string, types []string, after Cursor, limit int) ([]FeedEvent, string, error) {
	// The location is a column of the signer and belongs to the last thing they did.
	rows, err := q.Query(ctx, `
		WITH page AS (
			SELECT document_id, seq, type, signer_id, at, body
			FROM document_event
			WHERE organization_id = $1 AND type = ANY($2)
				AND at <= $3 AND (at < $3 OR document_id > $4 OR document_id = $4 AND seq < $5)
			ORDER BY at DESC, document_id, seq DESC
			LIMIT $6
		)
		SELECT page.document_id::text, page.seq, page.type, page.at AT TIME ZONE 'UTC', d.title, coalesce(s.name, ''), coalesce(page.body->>'ip', ''),
			CASE WHEN page.at = greatest(s.opened_at, s.signed_at, s.declined_at) THEN s.location ELSE '' END,
			coalesce(page.body->'data'->>'reason', '')
		FROM page
		JOIN document d ON d.id = page.document_id
		LEFT JOIN signer s ON s.id = page.signer_id AND s.document_id = page.document_id
		ORDER BY page.at DESC, page.document_id, page.seq DESC
	`, orgID, types, after.At, after.ID, after.Seq, limit+1)
	if err != nil {
		return nil, "", err
	}
	events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[FeedEvent])
	if err != nil {
		return nil, "", err
	}
	page, next := cut(events, limit, func(e FeedEvent) Cursor { return Cursor{At: e.At, ID: e.DocumentID, Seq: e.Seq} })
	return page, next, nil
}

// JournalEvent is a line of the journal of one document.
type JournalEvent struct {
	Seq       int             `json:"seq"`
	Type      string          `json:"type"`
	At        time.Time       `json:"at"` // UTC
	SignerID  *string         `json:"signer_id"`
	Actor     json.RawMessage `json:"actor" swaggertype:"object"` // kind, id, name, email and key_id
	IP        string          `json:"ip"`
	UserAgent string          `json:"user_agent"`
	Data      json.RawMessage `json:"data" swaggertype:"object"` // depends on the type
	Hash      string          `json:"hash"`                      // in hex
}

// Journal returns the whole journal of a document. A line that was changed past the application is
// still shown, as far as it can be read.
func (q *DocumentQueries) Journal(ctx context.Context, orgID, docID string) ([]JournalEvent, error) {
	rows, err := q.Query(ctx, `
		SELECT e.seq, e.type, e.at AT TIME ZONE 'UTC', e.signer_id::text, e.body->'actor', coalesce(e.body->>'ip', ''),
			coalesce(e.body->>'ua', ''), e.body->'data', encode(e.hash, 'hex')
		FROM document_event e JOIN document d ON d.id = e.document_id
		WHERE d.organization_id = $1 AND d.id = $2 ORDER BY e.seq
	`, orgID, docID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[JournalEvent])
}
