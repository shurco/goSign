package queries

import (
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// The system emails go to the files of the build. No row of an organization is lost or changed.
func TestMailTemplatesMigration_RoundTrip(t *testing.T) {
	const (
		migration = 20261225000005 // the migration under test
		before    = 20261225000004
		rows      = `SELECT string_agg((to_jsonb(e) - 'is_system')::text, E'\n' ORDER BY id) FROM email_template e WHERE organization_id IS NOT NULL`
		others    = `SELECT count(*)::text FROM email_template WHERE organization_id IS NULL`
	)
	pool := testutil.NewTestDBAt(t, before)
	migrations := schemaMigrations(t, pool)
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organization (id, name) SELECT ('00000000-0000-4000-8000-00000000000' || n)::uuid, 'Acme' FROM generate_series(1, 2) n`)
	exec(`INSERT INTO email_template (organization_id, name, locale, subject, content, created_at, updated_at)
		SELECT o.id, v.name, v.locale, v.subject, E' text\r\n{{broken \\ ''я''\t', '2026-01-01', NULL
		FROM organization o, (VALUES ('invitation', 'en', 'Own'), ('invitation', 'ru', NULL), ('verify_email', 'en', ''), ('any', 'zh', 'x'), ('any', NULL, 'x')) v (name, locale, subject)`)
	want := text(t, pool, rows)
	if lines := strings.Count(want, "\n") + 1; lines != 10 {
		t.Fatalf("%d rows of organizations, want 10", lines)
	}
	assertState := func(step, wantOthers string) {
		t.Helper()
		if got := text(t, pool, rows); got != want {
			t.Errorf("%s: rows of organizations = %s, want %s", step, got, want)
		}
		if got := text(t, pool, others); got != wantOthers {
			t.Errorf("%s: %s rows without an organization, want %s", step, got, wantOthers)
		}
	}

	// Nobody knows whose the row is, so nothing is deleted.
	for _, row := range []string{
		`'letter', FALSE, 'en'`, `'letter', NULL, 'en'`, `'letter', TRUE, 'en'`,
		`'invitation', TRUE, 'zh'`, `'invitation', TRUE, NULL`,
	} {
		exec(`INSERT INTO email_template (name, is_system, locale, content) VALUES (` + row + `, 'strange')`)
		_, err := migrations.UpTo(t.Context(), migration)
		if err == nil || !strings.Contains(err.Error(), "1 email template(s) without an organization") {
			t.Fatalf("up with the row %s: %v, want a refusal", row, err)
		}
		assertState("refused", "29")
		_, query, _ := strings.Cut(err.Error(), "Find them with ")
		query, _, _ = strings.Cut(query, ", give each one")
		if got := text(t, pool, `SELECT string_agg(content, ',') FROM (`+query+`) found`); got != "strange" {
			t.Errorf("the query of the message for the row %s finds %s", row, got)
		}
		exec(`DELETE FROM email_template WHERE content = 'strange'`)
	}

	for _, step := range []string{"up", "up again"} {
		if _, err := migrations.UpTo(t.Context(), migration); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		assertState(step, "0")
		if _, err := pool.Exec(t.Context(), `INSERT INTO email_template (name, content) VALUES ('a', 'b')`); err == nil {
			t.Errorf("%s: a row without an organization is stored", step)
		}
		if _, err := migrations.DownTo(t.Context(), before); err != nil {
			t.Fatalf("down: %v", err)
		}
		assertState("down", "0")
		if got := text(t, pool, `SELECT count(*)::text FROM email_template WHERE is_system IS NOT FALSE`); got != "0" {
			t.Errorf("down: %s system rows", got)
		}
	}

	// The migrations before this one still go down.
	if _, err := migrations.DownTo(t.Context(), 20251031211637); err != nil {
		t.Errorf("down to the version without email templates: %v", err)
	}
}
