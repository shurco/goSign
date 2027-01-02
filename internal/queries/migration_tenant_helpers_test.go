package queries

import (
	"database/sql"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/shurco/firmisto/internal/testutil"
)

const (
	beforeTenant = 20260320000001 // the schema with the table "account"
	tenant       = 20261224000001 // the migration under test

	ownerlessOrg = "00000000-0000-4000-8000-000000000001" // keeps templates that nobody owns
)

// oldDB is a database at the version before the tenant migration. Its methods add old
// rows. A row is named, and id(name) is its id, so a failed check prints names.
type oldDB struct {
	t     *testing.T
	pool  *pgxpool.Pool
	goose *goose.Provider
	names map[string]string // id to name
	rows  int               // orders created_at

	warnings []string // what the migrations said
}

func newOldDB(t *testing.T) *oldDB {
	t.Helper()

	db := &oldDB{t: t, names: map[string]string{ownerlessOrg: "ownerless"}}
	config := testutil.NewTestDBAt(t, beforeTenant).Config()
	config.ConnConfig.OnNotice = func(_ *pgconn.PgConn, notice *pgconn.Notice) {
		if notice.Severity == "WARNING" {
			db.warnings = append(db.warnings, notice.Message)
		}
	}
	var err error
	if db.pool, err = pgxpool.NewWithConfig(t.Context(), config); err != nil {
		t.Fatalf("create pool: %v", err)
	}
	t.Cleanup(db.pool.Close)
	sqlDB := stdlib.OpenDBFromPool(db.pool)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db.goose, err = goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("../../migrations"), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatalf("goose provider: %v", err)
	}
	return db
}

func (db *oldDB) up() {
	db.t.Helper()
	if _, err := db.goose.UpTo(db.t.Context(), tenant); err != nil {
		db.t.Fatalf("up: %v", err)
	}
	db.pool.Reset() // drop statements prepared on the other schema
}

func (db *oldDB) down() {
	db.t.Helper()
	if _, err := db.goose.DownTo(db.t.Context(), beforeTenant); err != nil {
		db.t.Fatalf("down: %v", err)
	}
	db.pool.Reset()
}

func (db *oldDB) exec(query string, args ...any) {
	db.t.Helper()
	if _, err := db.pool.Exec(db.t.Context(), query, args...); err != nil {
		db.t.Fatalf("exec %s: %v", query, err)
	}
}

// id gives the id of the named row. An empty name is NULL.
func (db *oldDB) id(name string) any {
	if name == "" {
		return nil
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(name)).String()
	db.names[id] = name
	return id
}

// at gives every new row its own time, later than the rows before it.
func (db *oldDB) at() time.Time {
	db.rows++
	return time.Date(2026, 1, 1, 0, 0, db.rows, 0, time.UTC)
}

func (db *oldDB) account(name string) {
	db.t.Helper()
	db.exec(`INSERT INTO account (id, name, timezone, locale, created_at, updated_at) VALUES ($1, $2, 'Europe/Riga', 'ru', $3, $3)`,
		db.id(name), name, db.at())
}

func (db *oldDB) user(name, account string) {
	db.t.Helper()
	db.exec(`INSERT INTO "user" (id, first_name, last_name, email, password, account_id, created_at, updated_at)
		VALUES ($1, $2::text, 'Test', $2::text || '@example.com', 'hash', $3, $4, $4)`, db.id(name), name, db.id(account), db.at())
}

// person is a user with an account of their own, as sign-up creates it.
func (db *oldDB) person(name string) {
	db.t.Helper()
	db.account(name + "'s account")
	db.user(name, name+"'s account")
}

func (db *oldDB) org(name, ownerAccount string) {
	db.t.Helper()
	db.exec(`INSERT INTO organization (id, name, owner_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)`,
		db.id(name), name, db.id(ownerAccount), db.at())
}

func (db *oldDB) member(org, account, role string) {
	db.t.Helper()
	db.exec(`INSERT INTO organization_member (id, organization_id, user_id, role, joined_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`,
		db.id(org+"/"+account), db.id(org), db.id(account), role, db.at())
}

func (db *oldDB) folder(name, account string) {
	db.t.Helper()
	db.exec(`INSERT INTO template_folder (id, name, account_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)`,
		db.id(name), name, db.id(account), db.at())
}

func (db *oldDB) template(name, org, folder string) {
	db.t.Helper()
	db.exec(`INSERT INTO template (id, name, slug, source, organization_id, folder_id, created_at, updated_at) VALUES ($1, $2, $2, 'web', $3, $4, $5, $5)`,
		db.id(name), name, db.id(org), db.id(folder), db.at())
}

func (db *oldDB) submission(name, template, author string) {
	db.t.Helper()
	db.exec(`INSERT INTO submission (id, template_id, created_by_user_id, slug, source, submitters_order, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'web', '0', $5, $5)`, db.id(name), db.id(template), db.id(author), name, db.at())
}

func (db *oldDB) webhook(name, account string) {
	db.t.Helper()
	db.exec(`INSERT INTO webhook (id, account_id, url, secret) VALUES ($1, $2, $3, 'secret')`, db.id(name), db.id(account), name)
}

func (db *oldDB) apiKey(name, account string) {
	db.t.Helper()
	db.exec(`INSERT INTO api_key (id, account_id, name, key_hash) VALUES ($1, $2, $3, $3)`, db.id(name), db.id(account), name)
}

func (db *oldDB) emailTemplate(name, account, org string) {
	db.t.Helper()
	db.exec(`INSERT INTO email_template (id, account_id, organization_id, name, content) VALUES ($1, $2, $3, $4, 'text')`,
		db.id(name), db.id(account), db.id(org), name)
}

func (db *oldDB) invitation(name, org, inviterAccount string) {
	db.t.Helper()
	db.exec(`INSERT INTO organization_invitation (id, organization_id, email, role, token, expires_at, invited_by_id)
		VALUES ($1, $2, $3::text || '@example.com', 'member', $3::text || ' token', now() + interval '7 days', $4)`,
		db.id(name), db.id(org), name, db.id(inviterAccount))
}

// pairs runs a query for two text columns and returns them as a map with names in place of ids.
func (db *oldDB) pairs(query string, args ...any) map[string]string {
	db.t.Helper()

	rows, err := db.pool.Query(db.t.Context(), query, args...)
	if err != nil {
		db.t.Fatalf("query %s: %v", query, err)
	}
	pairs := make(map[string]string)
	var key, value sql.NullString
	if _, err := pgx.ForEachRow(rows, []any{&key, &value}, func() error {
		if _, ok := pairs[db.name(key)]; ok {
			return fmt.Errorf("two rows for %q", db.name(key))
		}
		pairs[db.name(key)] = db.name(value)
		return nil
	}); err != nil {
		db.t.Fatalf("query %s: %v", query, err)
	}
	return pairs
}

func (db *oldDB) name(value sql.NullString) string {
	if name, ok := db.names[value.String]; ok {
		return name
	}
	return value.String
}

// assertPairs compares the rows of a query with the wanted map.
func (db *oldDB) assertPairs(what string, want map[string]string, query string, args ...any) {
	db.t.Helper()
	got := db.pairs(query, args...)
	for _, key := range slices.Sorted(maps.Keys(want)) {
		if value, ok := got[key]; !ok {
			db.t.Errorf("%s: no %q", what, key)
		} else if value != want[key] {
			db.t.Errorf("%s: %q = %q, want %q", what, key, value, want[key])
		}
		delete(got, key)
	}
	if len(got) > 0 {
		db.t.Errorf("%s: unexpected %q", what, got)
	}
}

// assertOwners checks the organization of every row of the table.
func (db *oldDB) assertOwners(table string, want map[string]string) {
	db.t.Helper()
	db.assertPairs(table, want, `SELECT id::text, organization_id::text FROM `+table)
}

// assertMembers checks the members of one organization and their roles.
func (db *oldDB) assertMembers(org string, want map[string]string) {
	db.t.Helper()
	db.assertPairs("members of "+org, want,
		`SELECT user_id::text, role FROM organization_member WHERE organization_id = $1`, db.id(org))
}

const countRows = `
	SELECT table_name, (xpath('/row/n/text()', query_to_xml(format('SELECT count(*) AS n FROM public.%I', table_name), false, true, '')))[1]::text
	FROM information_schema.tables
	WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND table_name <> 'goose_db_version'`

// assertCounts compares the number of rows in every table with the numbers taken before.
// diff holds the tables that must differ, "" for a table that must be gone.
func (db *oldDB) assertCounts(before, diff map[string]string) {
	db.t.Helper()
	want := maps.Clone(before)
	maps.Copy(want, diff)
	maps.DeleteFunc(want, func(_, count string) bool { return count == "" })
	db.assertPairs("row counts", want, countRows)
}

// schemaObjects lists columns, constraints, indexes and triggers with their definitions.
const schemaObjects = `
	SELECT 'column ' || table_name || '.' || column_name, concat_ws(' ', udt_name, character_maximum_length, is_nullable, column_default)
	FROM information_schema.columns WHERE table_schema = 'public'
	UNION ALL
	SELECT 'constraint ' || conrelid::regclass || '.' || conname, pg_get_constraintdef(oid)
	FROM pg_constraint WHERE connamespace = 'public'::regnamespace AND contype <> 'n'
	UNION ALL
	SELECT 'index ' || indexname, indexdef FROM pg_indexes WHERE schemaname = 'public'
	UNION ALL
	SELECT 'trigger ' || tgrelid::regclass || '.' || tgname, tgenabled::text || ' ' || pg_get_triggerdef(oid)
	FROM pg_trigger WHERE NOT tgisinternal`

// assertOldSchema compares the schema after Down with the one before Up. One index differs on
// purpose: before Up it held the email templates of all organizations together, so two of them
// could not have one with the same name. The new version allows that, and Down must not fail on it.
func (db *oldDB) assertOldSchema(before map[string]string) {
	db.t.Helper()
	want := maps.Clone(before)
	const index = "index unique_global_template_name_locale"
	want[index] = strings.Replace(want[index], "(account_id IS NULL)", "((account_id IS NULL) AND (organization_id IS NULL))", 1)
	db.assertPairs("schema after down", want, schemaObjects)
}
