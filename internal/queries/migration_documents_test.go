package queries

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/testutil"
)

const (
	documents       = 20261230000001 // the migration under test
	beforeDocuments = 20261225000008
)

// addDocument stores a document of User1 with a form and one event.
func addDocument(t *testing.T, pool *pgxpool.Pool, status string) (id string) {
	t.Helper()

	id = text(t, pool, `
		INSERT INTO document (organization_id, created_by, title, locale, status, snapshot, snapshot_sha256)
		VALUES ($1, $2, 'Contract', 'en', $3, '{"version": 1}', 'hash') RETURNING id::text
	`, testutil.User1.OrganizationID, testutil.User1.ID, status)
	mustExec(t, pool, `
		INSERT INTO document_event (document_id, organization_id, seq, type, at, body, prev_hash, hash)
		VALUES ($1, $2, 1, 'document.created', now(), '{}', '', '')
	`, id, testutil.User1.OrganizationID)
	return id
}

func mustExec(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()

	if _, err := pool.Exec(t.Context(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// refused fails the test if the statement runs or stops for another reason.
func refused(t *testing.T, pool *pgxpool.Pool, reason, query string, args ...any) {
	t.Helper()

	if _, err := pool.Exec(t.Context(), query, args...); err == nil || !strings.Contains(err.Error(), reason) {
		t.Errorf("%s: %v, want an error with %q", query, err, reason)
	}
}

// Down keeps the tables while there is a document.
func TestDocuments_Migration(t *testing.T) {
	const structure = `SELECT concat_ws(',', to_regclass('document'), to_regclass('signer'), to_regclass('document_event'), to_regproc('fn_refuse_change'))`

	pool := testutil.NewTestDB(t)
	migrations := schemaMigrations(t, pool)
	want := text(t, pool, structure)
	mustExec(t, pool, `DELETE FROM file`) // those of the fixtures would stop Down before the documents

	mustExec(t, pool, `INSERT INTO document (organization_id, title, locale) VALUES ($1, 'Contract', 'en')`, testutil.User1.OrganizationID)
	if _, err := migrations.DownTo(t.Context(), beforeDocuments); err == nil || !strings.Contains(err.Error(), "1 row(s)") {
		t.Fatalf("down with a document: %v, want a refusal that counts it", err)
	}
	if got := text(t, pool, structure); got != want {
		t.Errorf("structure after the refusal = %q, want %q", got, want)
	}

	mustExec(t, pool, `DELETE FROM document`)
	if _, err := migrations.DownTo(t.Context(), beforeDocuments); err != nil {
		t.Fatalf("down: %v", err)
	}
	if got := text(t, pool, structure); got != "" {
		t.Errorf("structure after down = %q, want none", got)
	}
	if _, err := migrations.UpTo(t.Context(), documents); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if got := text(t, pool, structure); got != want {
		t.Errorf("structure after up = %q, want %q", got, want)
	}
}

func TestEvent_ImmutableTrigger(t *testing.T) {
	pool := testutil.NewTestDB(t)
	id := addDocument(t, pool, "sent")

	refused(t, pool, "does not change", `UPDATE document_event SET type = 'document.voided' WHERE document_id = $1`, id)
	refused(t, pool, "does not change", `DELETE FROM document_event WHERE document_id = $1`, id)
	refused(t, pool, "document_event_document_id_fkey", `DELETE FROM document WHERE id = $1`, id)

	acme := text(t, pool, `INSERT INTO organization (name) VALUES ('Acme') RETURNING id::text`)
	mustExec(t, pool, `INSERT INTO document (organization_id, title, locale) VALUES ($1, 'Contract', 'en')`, acme)
	refused(t, pool, "document_organization_id_fkey", `DELETE FROM organization WHERE id = $1`, acme)
}

func TestDocument_SnapshotFrozen(t *testing.T) {
	pool := testutil.NewTestDB(t)
	changes := []string{
		`UPDATE document SET snapshot = '{"version":  1}' WHERE id = $1`, // only a space more
		`UPDATE document SET snapshot_sha256 = 'other' WHERE id = $1`,
		`UPDATE document SET organization_id = '` + testutil.User2.OrganizationID + `' WHERE id = $1`,
	}

	draft := addDocument(t, pool, "draft")
	for _, change := range changes {
		mustExec(t, pool, change, draft)
	}
	mustExec(t, pool, `UPDATE document SET status = 'sent', snapshot = '{}', snapshot_sha256 = 'sent' WHERE id = $1`, draft)

	for _, status := range []string{"sent", "completed", "declined", "expired", "voided"} {
		id := addDocument(t, pool, status)
		for _, change := range changes {
			refused(t, pool, "after it was sent", change, id)
		}
		refused(t, pool, "after it was sent", `UPDATE document SET status = 'draft' WHERE id = $1`, id)
	}

	// The state still moves, and the author and the template may go.
	sent := addDocument(t, pool, "sent")
	mustExec(t, pool, `UPDATE document SET status = 'completed', created_by = NULL, template_id = NULL WHERE id = $1`, sent)
}

// Only a draft, or one that was given up, is without a form.
func TestDocument_NeedsSnapshot(t *testing.T) {
	pool := testutil.NewTestDB(t)
	const insert = `INSERT INTO document (organization_id, title, locale, status) VALUES ($1, 'Contract', 'en', $2)`

	for _, status := range []string{"draft", "voided"} {
		mustExec(t, pool, insert, testutil.User1.OrganizationID, status)
	}
	for _, status := range []string{"sent", "completed", "declined", "expired"} {
		refused(t, pool, "document_has_snapshot", insert, testutil.User1.OrganizationID, status)
	}
}
