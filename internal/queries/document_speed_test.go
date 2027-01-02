package queries

import (
	"os"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

// TestDocuments_Speed measures the lists with 50 000 documents and 250 000 events. It takes long, so
// it runs only on request:
//
//	FIRMISTO_MEASURE=1 go test -run TestDocuments_Speed -v ./internal/queries
func TestDocuments_Speed(t *testing.T) {
	if os.Getenv("FIRMISTO_MEASURE") == "" {
		t.Skip("set FIRMISTO_MEASURE=1 to measure")
	}
	pool := testutil.NewTestDB(t)
	org, user := testutil.User1.OrganizationID, testutil.User1.ID
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO document (organization_id, title, locale, status, snapshot, snapshot_sha256, created_at, sent_at)
			SELECT $1, 'Document ' || i, 'en', (ARRAY['draft', 'sent', 'sent', 'completed', 'voided'])[i % 5 + 1], '{}', '\x00', now() - i * interval '1 minute',
				CASE WHEN i % 5 > 0 THEN now() - i * interval '1 minute' END
			FROM generate_series(1, 50000) i`, []any{org}},
		{`INSERT INTO signer (document_id, role_id, position, name, email, status, delivery)
			SELECT id, i, i, 'Signer ' || i, CASE WHEN i = 1 AND random() < 0.01 THEN $1 ELSE i || '@example.com' END,
				CASE WHEN i = 1 THEN 'invited' ELSE 'waiting' END, 'link'
			FROM document, generate_series(1, 2) i`, []any{testutil.User1.Email}},
		{`INSERT INTO document_event (document_id, organization_id, seq, type, at, body, prev_hash, hash)
			SELECT id, organization_id, i, (ARRAY['document.created', 'document.sent', 'signer.invited', 'signer.opened', 'signer.signed'])[i],
				created_at + i * interval '1 second', '{}', '\x00', '\x00'
			FROM document, generate_series(1, 5) i`, nil},
		{`ANALYZE`, nil},
	} {
		if _, err := pool.Exec(t.Context(), statement.sql, statement.args...); err != nil {
			t.Fatalf("fill the database: %v", err)
		}
	}

	q := &DocumentQueries{Pool: pool}
	list := func(group, search string) func() error {
		return func() error {
			_, _, err := q.Documents(t.Context(), org, user, DocumentFilter{Group: group, Search: search, After: firstPage, Limit: 20})
			return err
		}
	}
	for name, read := range map[string]func() error{
		"documents": list("", ""), "documents, mine": list("mine", ""), "documents, others": list("others", ""),
		"documents, archive": list("archive", ""), "documents, search without a result": list("", "nothing"),
		"counts": func() error { _, err := q.CountDocuments(t.Context(), org, user); return err },
		"stats":  func() error { _, err := q.Stats(t.Context(), org); return err },
		"events": func() error {
			_, _, err := q.Feed(t.Context(), org, []string{"document.created", "signer.signed"}, firstPage, 10)
			return err
		},
	} {
		var slowest time.Duration
		for range 10 { // the plan of a prepared statement can change after a few runs
			start := time.Now()
			if err := read(); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			slowest = max(slowest, time.Since(start))
		}
		t.Logf("%-40s %v", name, slowest.Round(100*time.Microsecond))
	}
}
