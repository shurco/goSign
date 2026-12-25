package testutil

import "testing"

// A migration test loads old data, so the schema must stop at the version and hold no fixtures.
func TestNewTestDBAt(t *testing.T) {
	const version = 20251027000001 // the last migration before 20251030000001_add_auth_tables
	pool := NewTestDBAt(t, version)

	var (
		applied     int64
		users       int
		laterTables int
	)
	err := pool.QueryRow(t.Context(), `
		SELECT
			(SELECT max(version_id) FROM goose_db_version),
			(SELECT count(*) FROM "user"),
			(SELECT count(*) FROM information_schema.tables WHERE table_name IN ('email_template', 'email_verification_token'))
	`).Scan(&applied, &users, &laterTables)
	if err != nil {
		t.Fatalf("query schema: %v", err)
	}

	if applied != version || users != 0 || laterTables != 0 {
		t.Errorf("version = %d, users = %d, later tables = %d, want %d, 0, 0", applied, users, laterTables, int64(version))
	}
}
