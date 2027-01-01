package queries

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/testutil"
)

const (
	dropSubmission       = 20261230000002
	beforeDropSubmission = 20261230000001
	dropStorage          = 20261230000005
	beforeDropStorage    = 20261230000004
	templateContent      = 20261231000001
	beforeContent        = 20261230000007
	brandColumns         = 20270101000013
	beforeBrandColumns   = 20270101000012
	twoFactor            = 20270101000015
	beforeTwoFactor      = 20270101000014
	oidcSignIn           = 20270101000016
	beforeOIDCSignIn     = 20270101000015

	emptyDatabase = "To keep it, restore the backup and run the old version. To go on, start with an empty database."
)

// A migration that drops data of people has a row here for each check of its guard. The statement
// adds rows that the guard has to find, and rows that it has to let through.
var guards = []struct {
	name              string
	migration, before int64
	insert            string
	table             string
	count             int // rows that the message names
	advice            string
}{
	{"documents", dropSubmission, beforeDropSubmission, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme') RETURNING id),
			lease AS (INSERT INTO template (slug, name, source, organization_id) SELECT 'lease', 'Lease', 'web', id FROM org RETURNING id, organization_id)
		INSERT INTO submission (template_id, organization_id, slug, source, submitters_order)
		SELECT id, organization_id, number::text, 'api', '0' FROM lease, generate_series(1, 12) number`, "submission", 12, emptyDatabase},
	{"journal", dropSubmission, beforeDropSubmission, `
		INSERT INTO event (type, resource_type, resource_id) VALUES ('submission.created', 'submission', gen_random_uuid())`, "event", 1, emptyDatabase},
	{"webhooks with old names", dropSubmission, beforeDropSubmission, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme') RETURNING id)
		INSERT INTO webhook (organization_id, url, secret, events)
		SELECT id, 'https://hook.example', 'secret', events::jsonb
		FROM org, (VALUES ('["submission.completed"]'), ('["document.created", "submitter.opened"]'), ('["*"]'), ('["document.completed"]'), ('[]')) v (events)`, "webhook", 2,
		`These webhooks wait for events that nothing sends any more. The README shows under "Documents of earlier versions" how to delete only them.`},
	{"templates", dropStorage, beforeDropStorage, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme') RETURNING id)
		INSERT INTO template (slug, name, source, organization_id) SELECT 'lease', 'Lease', 'web', id FROM org`, "template", 1, emptyDatabase},
	{"documents without templates", dropStorage, beforeDropStorage, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme') RETURNING id)
		INSERT INTO document (organization_id, title, locale) SELECT id, 'Lease', 'en' FROM org`, "document", 1, emptyDatabase},
	{"stored pages", dropStorage, beforeDropStorage, `
		WITH blob AS (INSERT INTO storage_blob (filename, byte_size) VALUES ('0.jpg', 1) RETURNING id)
		INSERT INTO storage_attachment (blob_id, record_type, record_id, name, service_name)
		SELECT id, 'Template', gen_random_uuid(), 'documents', 'disk' FROM blob`, "storage_attachment", 1, emptyDatabase},
	{"templates of the old shape", templateContent, beforeContent, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme') RETURNING id)
		INSERT INTO template (slug, name, source, organization_id) SELECT 'lease', 'Lease', 'web', id FROM org`, "template", 1, emptyDatabase},
	{"brand settings", brandColumns, beforeBrandColumns, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme'), ('Empty') RETURNING id, name)
		INSERT INTO brand (organization_id, settings)
		SELECT id, CASE name WHEN 'Acme' THEN '{"company_name": "Acme"}'::jsonb ELSE '{}' END FROM org`, "brand", 1, emptyDatabase},
	{"branding assets", brandColumns, beforeBrandColumns, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme') RETURNING id)
		INSERT INTO branding_asset (organization_id, type, file_path, mime_type) SELECT id, 'logo', 'a.png', 'image/png' FROM org`, "branding_asset", 1, emptyDatabase},
	{"custom domains", brandColumns, beforeBrandColumns, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme') RETURNING id)
		INSERT INTO custom_domain (organization_id, domain) SELECT id, 'example.com' FROM org`, "custom_domain", 1, emptyDatabase},
	{"2FA of the old format", twoFactor, beforeTwoFactor, `
		INSERT INTO "user" (first_name, last_name, email, password, otp_secret, otp_enabled)
		VALUES ('a', 'b', 'a@example.com', 'c', '{"secret": "x"}', true), ('a', 'b', 'b@example.com', 'c', '{}', false)`, `"user"`, 1, emptyDatabase},
	{"links to Google and GitHub", oidcSignIn, beforeOIDCSignIn, `
		WITH u AS (INSERT INTO "user" (first_name, last_name, email, password) VALUES ('a', 'b', 'a@example.com', 'c') RETURNING id)
		INSERT INTO oauth_account (user_id, provider, provider_user_id) SELECT id, 'google', '1' FROM u`, "oauth_account", 1, emptyDatabase},
}

// The migration stops, says why and leaves everything as it was. Without these rows it goes up, down
// and up again.
func TestMigrations_StopOnOldData(t *testing.T) {
	for _, tt := range guards {
		t.Run(tt.name, func(t *testing.T) {
			pool := testutil.NewTestDBAt(t, tt.before)
			migrations := schemaMigrations(t, pool)
			mustExec(t, pool, tt.insert)
			content := `SELECT string_agg(to_jsonb(r)::text, E'\n' ORDER BY to_jsonb(r)::text) FROM ` + tt.table + ` r`
			before := text(t, pool, content)

			_, err := migrations.UpTo(t.Context(), tt.migration)
			// "user" is a reserved word in SQL; the message names the table without quotes
			want := fmt.Sprintf("%s has %d rows. Data of versions before 1.0 is not carried over. Nothing was deleted.\n%s", strings.Trim(tt.table, `"`), tt.count, tt.advice)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("up with old data: %v, want %q", err, want)
			}
			if after := text(t, pool, content); after != before {
				t.Errorf("%s after the refusal = %s, want %s", tt.table, after, before)
			}
			if version, err := migrations.GetDBVersion(t.Context()); err != nil || version != tt.before {
				t.Errorf("version after the refusal = %d, %v, want %d", version, err, tt.before)
			}

			mustExec(t, pool, `DELETE FROM `+tt.table)
			for _, step := range []struct {
				name string
				run  func() error
			}{
				{"up", func() error { _, err := migrations.UpTo(t.Context(), tt.migration); return err }},
				{"down", func() error { _, err := migrations.DownTo(t.Context(), tt.before); return err }},
				{"up again", func() error { _, err := migrations.UpTo(t.Context(), tt.migration); return err }},
			} {
				if err := step.run(); err != nil {
					t.Fatalf("%s without old data: %v", step.name, err)
				}
			}
		})
	}
}

// structure describes the tables with the names: columns, indexes, constraints and triggers.
func structure(t *testing.T, pool *pgxpool.Pool, tables ...string) string {
	t.Helper()

	return text(t, pool, `
		WITH old AS (SELECT oid, relname FROM pg_class WHERE relname = ANY($1) AND relnamespace = 'public'::regnamespace)
		SELECT COALESCE(string_agg(line, E'\n' ORDER BY line), '') FROM (
			SELECT concat_ws(' ', 'column', table_name, column_name, udt_name, character_maximum_length, is_nullable, column_default)
			FROM information_schema.columns WHERE table_schema = 'public' AND table_name IN (SELECT relname FROM old)
			UNION ALL SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename IN (SELECT relname FROM old)
			UNION ALL SELECT concat_ws(' ', 'constraint', relname, conname, pg_get_constraintdef(c.oid)) FROM pg_constraint c JOIN old ON old.oid = conrelid
			UNION ALL SELECT pg_get_triggerdef(t.oid) FROM pg_trigger t JOIN old ON old.oid = tgrelid WHERE NOT tgisinternal
		) l (line)`, tables)
}

// Down builds the old tables as they were, because the migrations before this one change them on
// their way back. What is not in these tables stays.
func TestDropSubmission_RoundTrip(t *testing.T) {
	const (
		kept = `SELECT concat_ws(' ', (SELECT count(*) FROM template), (SELECT count(*) FROM webhook), (SELECT count(*) FROM document))`
	)
	pool := testutil.NewTestDBAt(t, beforeDropSubmission)
	old := []string{"submission", "submitter", "event"}
	migrations := schemaMigrations(t, pool)
	mustExec(t, pool, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme') RETURNING id),
			lease AS (INSERT INTO template (slug, name, source, organization_id) SELECT 'lease', 'Lease', 'web', id FROM org),
			hook AS (INSERT INTO webhook (organization_id, url, secret, events) SELECT id, 'https://hook.example', 'secret', '["*", "document.created"]' FROM org)
		INSERT INTO document (organization_id, title, locale) SELECT id, 'Lease', 'en' FROM org`)
	want := structure(t, pool, old...)
	if n := strings.Count(want, "column "); n < 39 {
		t.Fatalf("%d columns in %s, want 39", n, want)
	}

	for _, step := range []string{"up", "up again"} {
		if _, err := migrations.UpTo(t.Context(), dropSubmission); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if got := structure(t, pool, old...); got != "" {
			t.Errorf("%s: structure = %s, want none", step, got)
		}
		if got := text(t, pool, kept); got != "1 1 1" {
			t.Errorf("%s: templates, webhooks and documents = %s, want one of each", step, got)
		}
		if _, err := migrations.DownTo(t.Context(), beforeDropSubmission); err != nil {
			t.Fatalf("down: %v", err)
		}
		if got := structure(t, pool, old...); got != want {
			t.Errorf("down: structure = %s, want %s", got, want)
		}
	}
}

// Down of the last old tables. The files of the new store stay.
func TestDropStorage_RoundTrip(t *testing.T) {
	const kept = `SELECT concat_ws(' ', (SELECT count(*) FROM webhook), (SELECT count(*) FROM file))`
	pool := testutil.NewTestDBAt(t, beforeDropStorage)
	old := []string{"storage_blob", "storage_attachment"}
	migrations := schemaMigrations(t, pool)
	mustExec(t, pool, `
		WITH org AS (INSERT INTO organization (name) VALUES ('Acme') RETURNING id),
			hook AS (INSERT INTO webhook (organization_id, url, secret) SELECT id, 'https://hook.example', 'secret' FROM org)
		INSERT INTO file (organization_id, kind, backend, storage_key, sha256, size, mime)
		SELECT id, 'page', 'local', 'page', '', 0, 'application/pdf' FROM org`)
	want := structure(t, pool, old...)
	if n := strings.Count(want, "column "); n != 12 {
		t.Fatalf("%d columns in %s, want 12", n, want)
	}

	for _, step := range []string{"up", "up again"} {
		if _, err := migrations.UpTo(t.Context(), dropStorage); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if got := structure(t, pool, old...); got != "" {
			t.Errorf("%s: structure = %s, want none", step, got)
		}
		if got := text(t, pool, kept); got != "1 1" {
			t.Errorf("%s: webhooks and files = %s, want one of each", step, got)
		}
		if _, err := migrations.DownTo(t.Context(), beforeDropStorage); err != nil {
			t.Fatalf("down: %v", err)
		}
		if got := structure(t, pool, old...); got != want {
			t.Errorf("down: structure = %s, want %s", got, want)
		}
	}
}
