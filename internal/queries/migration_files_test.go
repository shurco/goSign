package queries

import (
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// Down keeps the table while there is a file. The file of a document may come after it was sent.
func TestFiles_Migration(t *testing.T) {
	const (
		structure = `SELECT concat_ws(',', to_regclass('file'), (SELECT column_name FROM information_schema.columns
			WHERE table_name = 'document' AND column_name = 'file_id'))`
		beforeFiles = dropSubmission
	)

	pool := testutil.NewTestDB(t)
	migrations := schemaMigrations(t, pool)
	want := text(t, pool, structure)
	mustExec(t, pool, `DELETE FROM file`) // those of the fixtures

	id := addDocument(t, pool, "sent")
	mustExec(t, pool, `
		WITH signed AS (INSERT INTO file (organization_id, kind, backend, storage_key, sha256, size, mime)
			VALUES ($2, 'signed', 'local', 'key', '', 0, 'application/pdf') RETURNING id)
		UPDATE document SET file_id = signed.id FROM signed WHERE document.id = $1`, id, testutil.User1.OrganizationID)
	refused(t, pool, "document_file_id_fkey", `DELETE FROM file`)

	if _, err := migrations.DownTo(t.Context(), beforeFiles); err == nil || !strings.Contains(err.Error(), "1 row(s)") {
		t.Fatalf("down with a file: %v, want a refusal that counts it", err)
	}
	if got := text(t, pool, structure); got != want {
		t.Errorf("structure after the refusal = %q, want %q", got, want)
	}

	mustExec(t, pool, `UPDATE document SET file_id = NULL`)
	mustExec(t, pool, `DELETE FROM file`)
	if _, err := migrations.DownTo(t.Context(), beforeFiles); err != nil {
		t.Fatalf("down: %v", err)
	}
	if got := text(t, pool, structure); got != "" {
		t.Errorf("structure after down = %q, want none", got)
	}
	// The next migration that drops a table refuses the template of the fixtures.
	if _, err := migrations.UpTo(t.Context(), beforeDropStorage); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if got := text(t, pool, structure); got != want {
		t.Errorf("structure after up = %q, want %q", got, want)
	}
}
