package queries

import "testing"

const (
	dropLegacy       = 20270101000018
	beforeDropLegacy = 20270101000016
)

const legacyTables = `
	SELECT table_name, (xpath('/row/n/text()', query_to_xml(format('SELECT count(*) AS n FROM public.%I', table_name), false, true, '')))[1]::text
	FROM information_schema.tables
	WHERE table_schema = 'public' AND table_name LIKE 'legacy\_%'`

// The tables of the way back go away. Down makes them again, empty, because the Down of the
// tenant migration reads them.
func TestMigration_DropLegacy(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	up := func(version int64) {
		t.Helper()
		if _, err := db.goose.UpTo(t.Context(), version); err != nil {
			t.Fatalf("up to %d: %v", version, err)
		}
		db.pool.Reset()
	}

	up(beforeDropLegacy)
	schema := db.pairs(schemaObjects)
	up(dropLegacy)
	db.assertPairs("legacy tables after up", map[string]string{}, legacyTables)

	if _, err := db.goose.DownTo(t.Context(), beforeDropLegacy); err != nil {
		t.Fatalf("down: %v", err)
	}
	db.pool.Reset()
	db.assertPairs("schema after down", schema, schemaObjects)
	db.assertPairs("legacy tables after down",
		map[string]string{"legacy_account": "0", "legacy_user_account": "0", "legacy_template_folder": "0"}, legacyTables)

	db.down()
	db.assertPairs("accounts", map[string]string{"alice@example.com": "personal"},
		`SELECT u.email, a.type FROM "user" u JOIN account a ON a.id = u.account_id`)
}
