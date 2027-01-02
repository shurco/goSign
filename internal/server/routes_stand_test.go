package server

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/appdir"
)

// stand is an organization with a user of every role and one object of every kind. All its ids,
// names and addresses have the mark, so an answer or a row of this organization is easy to find.
type stand struct {
	mark string
	pdf  string // the content of a PDF: a request body needs a file
}

// standObjects are the names that a row of privateRoutes can use for an id, like {template}.
var standObjects = []string{
	"organization", "membership", "invitation", "folder", "template", "document", "signer", "key", "webhook", "page", "job", "draft", "signing", "export", "batch",
	"viewer", "member", "admin", "owner", "server", "guest", // users: server is a viewer who administers the server
	"delivery",
	"session", // of a person, with the id of its user; the ids follow the order, so a new object goes to the end
}

const standTOTP = "JBSWY3DPEHPK3PXP"

const standSQL = `
INSERT INTO "user" (id, first_name, last_name, email, role, email_verified, password, otp_secret)
SELECT v.id::uuid, v.name, '{mark}', v.name || '-{mark}@example.com', v.role, true, u.password, '{totp}'
FROM "user" u, (VALUES ('{viewer}', 'viewer', 1), ('{member}', 'member', 1), ('{admin}', 'admin', 1),
	('{owner}', 'owner', 1), ('{server}', 'server', 3), ('{guest}', 'guest', 1)) v (id, name, role)
WHERE u.email = 'user1@firmisto.local';
INSERT INTO session (id, user_id, refresh_hash, method, expires_at)
SELECT id, id, '', 'password', now() + interval '1 day' FROM "user" WHERE email LIKE '%-{mark}@example.com';
INSERT INTO organization (id, name, settings) VALUES ('{organization}', 'Organization {mark}', '{"embed_origins": ["https://{mark}.example"]}');
INSERT INTO organization_member (organization_id, user_id, role) VALUES
	('{organization}', '{viewer}', 'viewer'), ('{organization}', '{member}', 'member'), ('{organization}', '{admin}', 'admin'),
	('{organization}', '{owner}', 'owner'), ('{organization}', '{server}', 'viewer');
INSERT INTO organization_member (id, organization_id, user_id, role) VALUES ('{membership}', '{organization}', '{guest}', 'viewer');
INSERT INTO organization_invitation (id, organization_id, email, token_hash, expires_at, invited_by_id)
VALUES ('{invitation}', '{organization}', 'invited-{mark}@example.com', 'hash-{mark}', now() + interval '1 day', '{owner}');
INSERT INTO organization_invitation (organization_id, email, token_hash, expires_at, invited_by_id)
SELECT '{organization}', email, encode(sha256(split_part(email, '@', 1)::bytea), 'hex'), now() + interval '1 day', '{owner}'
FROM "user" WHERE email LIKE '%-{mark}@example.com';
INSERT INTO template_folder (id, name, organization_id) VALUES ('{folder}', 'Folder {mark}', '{organization}');
INSERT INTO template (id, slug, name, content, source, organization_id)
VALUES ('{template}', '{template}', 'Template {mark}', '{"version": 1,
	"roles": [{"id": "{signer}", "name": "First"}], "pages": [{"id": "{page}", "file_id": "{page}", "name": "Page"}],
	"fields": [{"id": "name", "type": "text", "name": "Name", "role_id": "{signer}", "places": [{"page_id": "{page}", "w": 0.1, "h": 0.1}]}]}',
	'web', '{organization}');
INSERT INTO template_favorite (template_id, user_id) SELECT '{template}', user_id FROM organization_member WHERE organization_id = '{organization}';
INSERT INTO file (id, organization_id, kind, backend, storage_key, sha256, size, mime, width, height)
VALUES ('{page}', '{organization}', 'page', 'local', '{organization}/page', '', 0, 'application/pdf', 612, 792);
INSERT INTO file (organization_id, kind, parent_id, backend, storage_key, sha256, size, mime)
VALUES ('{organization}', 'thumb', '{page}', 'local', '{organization}/thumb', sha256('thumb {mark}'), octet_length('thumb {mark}'), 'image/png');
INSERT INTO document (id, organization_id, created_by, title, locale, status, snapshot, snapshot_sha256, sent_at)
VALUES ('{document}', '{organization}', '{owner}', 'Document {mark}', 'en', 'sent', '{"version":1}', '\x00', now());
INSERT INTO signer (id, document_id, role_id, position, name, email, status, delivery)
VALUES ('{signer}', '{document}', 'first', 1, 'Signer {mark}', 'signer-{mark}@example.com', 'invited', 'email');
INSERT INTO document (id, organization_id, title, locale, snapshot) VALUES ('{draft}', '{organization}', 'Draft {mark}', 'en', '{
	"roles": [{"id": "first", "name": "First"}], "pages": [{"id": "p1", "file_id": "{page}"}],
	"fields": [{"id": "name", "type": "text", "role_id": "first", "places": [{"page_id": "p1", "w": 0.1, "h": 0.1}]}]}');
INSERT INTO signer (document_id, role_id, position, name, delivery) VALUES ('{draft}', 'first', 1, 'Signer {mark}', 'link');
INSERT INTO document_event (document_id, organization_id, seq, type, at, body, prev_hash, hash)
SELECT id, organization_id, 1, 'document.created', now(), '{"actor":{"name":"Owner {mark}"}}', '\x00', '\x00'
FROM document WHERE organization_id = '{organization}';
INSERT INTO api_key (id, organization_id, name, key_hash, role) VALUES ('{key}', '{organization}', 'Key {mark}', encode(sha256('key-{mark}'), 'hex'), 'admin');
INSERT INTO signing_key (id, organization_id, kind, name, cert_der, private_key, fingerprint, not_before, not_after, active)
VALUES ('{signing}', '{organization}', 'imported', 'Key {mark}', '{certificate}', 'encrypted', '{mark}', now(), now() + interval '1 year', true);
INSERT INTO webhook (id, organization_id, url, secret, enabled) VALUES ('{webhook}', '{organization}', 'https://{mark}.example', 'secret-{mark}', false);
INSERT INTO webhook_delivery (id, organization_id, webhook_id, event_id, event_type, payload, state)
VALUES ('{delivery}', '{organization}', '{webhook}', 'event-{mark}', 'ping', '{"data":{"document_id":"{mark}"}}', 'failed');
INSERT INTO batch (id, organization_id, template_id, file_name, delimiter, columns, state, total)
VALUES ('{batch}', '{organization}', '{template}', '{mark}.csv', ',', '["name","email"]', 'checked', 1);
INSERT INTO batch_row (batch_id, row_no, data, state) VALUES ('{batch}', 2, '["Row {mark}","row-{mark}@example.com"]', 'ready');
INSERT INTO brand (organization_id, name) VALUES ('{organization}', 'Brand {mark}');
INSERT INTO email_template (organization_id, name, subject, content) VALUES ('{organization}', 'invitation', '{mark}', '{mark}');
INSERT INTO export (id, organization_id, filter, state, error)
VALUES ('{export}', '{organization}', '{"from": "", "to": "", "states": ["completed"]}', 'failed', '{mark}');
INSERT INTO job (id, kind, payload, status, attempts, run_at, finished_at) VALUES ('{job}', 'test', '{"name":"{mark}"}', 'dead', 7, now(), now());
`

// newStand creates a stand. Call useDataDir before, because the page of the draft has a picture. The limits of requests count per user and per key, so a stand for every row of the
// table keeps the tests under them.
func (a accessApp) newStand(t *testing.T, redis *testutil.StubRedis, pdf string) stand {
	t.Helper()

	s := stand{mark: uuid.NewV4().String()[:8], pdf: pdf}
	a.exec(t, s.fill(t, standSQL, ""))
	thumb := filepath.Join(appdir.LcFiles(), s.id("organization"), "thumb")
	if err := errors.Join(os.MkdirAll(filepath.Dir(thumb), 0o700), os.WriteFile(thumb, []byte("thumb "+s.mark), 0o600)); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"viewer", "member", "admin", "owner", "server"} {
		_ = redis.Set("2fa_setup:"+s.id(user), s.fill(t, "{totp}", ""), time.Minute) // the stub never fails
	}
	return s
}

func (s stand) id(object string) string {
	return fmt.Sprintf("%s-0000-4000-8000-%012d", s.mark, slices.Index(standObjects, object)+1)
}

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

// fill puts the values of the stand into a path, a body or SQL. The token is the invitation of the sender.
func (s stand) fill(t *testing.T, text, sender string) string {
	t.Helper()

	return placeholder.ReplaceAllStringFunc(text, func(found string) string {
		switch name := strings.Trim(found, "{}"); name {
		case "mark":
			return s.mark
		case "mail": // the same name in every organization
			return "invitation?locale=en"
		case "letter": // the text of an email, in JSON
			return `{{define \"content\"}}New {{.SigningLink}}{{end}}`
		case "logoform":
			return formWith(t, "file", "logo.png", pngFile(t, 8, 8), nil)
		case "session": // of the sender; of the owner where a foreign one is named
			return s.id(cmp.Or(sender, "owner"))
		case "token":
			return sender + "-" + s.mark
		case "totp": // as the server stores it
			stored, err := secrets.Encrypt([]byte(standTOTP))
			if err != nil {
				t.Fatalf("encrypt: %v", err)
			}
			return stored
		case "code":
			return totpCode(t, standTOTP)
		case "pdfform": // both routes of an upload take it: the other fields are ignored
			return form(t, []byte(s.pdf), map[string]string{"name": "New"})
		case "csvform":
			return formWith(t, "file", "people.csv", []byte("name,email\nAnn,ann@example.com\n"), map[string]string{"template_id": s.id("template")})
		case "mapping":
			return `{"mapping":{"signer.` + s.id("signer") + `.name":0,"signer.` + s.id("signer") + `.email":1}}`
		case "certificate": // as PostgreSQL reads bytes
			return fmt.Sprintf(`\x%x`, standCert().Raw)
		case "keyfile":
			return keyForm(t, standCert(), "Key "+s.mark)
		default:
			if !slices.Contains(standObjects, name) {
				t.Fatalf("%s is not an object of the stand", found)
			}
			return s.id(name)
		}
	})
}

// objects returns the placeholders of the row that name an object of an organization.
func (r route) objects() []string {
	var found []string
	for _, name := range placeholder.FindAllString(r.path+r.body, -1) {
		if slices.Contains(standObjects, strings.Trim(name, "{}")) {
			found = append(found, name)
		}
	}
	return found
}

// auth is the sender with the name: a role of the stand or its key.
func (s stand) auth(t *testing.T, sender string) auth {
	t.Helper()

	if sender == "key" {
		return auth{"X-API-Key", "key-" + s.mark}
	}
	return as(t, testutil.FixtureUser{ID: s.id(sender)}, s.id("organization"))
}

// allowed tells what the matrix says about the sender.
func (r route) allowed(sender string) bool {
	role := sender
	if sender == "server" {
		if r.action == authz.ServerManage {
			return true
		}
		role = "viewer"
	}
	return slices.Contains(strings.Fields(rights[r.action]), role)
}

// data is every row of every table that has the text. An empty text gives the whole database.
func (a accessApp) data(t *testing.T, text string) map[string]string {
	t.Helper()

	rows, err := a.pool.Query(t.Context(), `SELECT tablename FROM pg_tables WHERE schemaname = 'public'`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	data := map[string]string{}
	for _, table := range tables {
		var content string
		// The time of the last use of a key is written after the answer, at any moment.
		err := a.pool.QueryRow(t.Context(), `
			SELECT COALESCE(string_agg(line, E'\n' ORDER BY line), '')
			FROM (SELECT (to_jsonb(r) - 'last_used_at')::text AS line FROM `+pgx.Identifier{table}.Sanitize()+` r) l
			WHERE strpos(line, $1) > 0 OR $1 = ''
		`, text).Scan(&content)
		if err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
		data[table] = content
	}
	return data
}

func (a accessApp) assertUnchanged(t *testing.T, step, text string, before map[string]string) {
	t.Helper()

	after := a.data(t, text)
	for _, table := range slices.Sorted(maps.Keys(before)) {
		if after[table] != before[table] {
			t.Errorf("%s: the table %s has changed", step, table)
		}
	}
}
