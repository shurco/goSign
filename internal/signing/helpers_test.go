package signing

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/testutil"
)

const (
	formJSON    = `{"version": 1, "title": "Contract <1>"}`
	answersJSON = `{"name": "Ann & Bob"}`
)

var paperConsent = acceptedConsent{Version: "1", Locale: "en"}

var sender = actor{Kind: string(authz.KindUser), ID: testutil.User1.ID, Name: testutil.User1.Name, Email: testutil.User1.Email}

func hexSum(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// testDB runs SQL that has to work.
type testDB struct {
	t    *testing.T
	pool *pgxpool.Pool
}

func (db testDB) exec(query string, args ...any) {
	db.t.Helper()

	if _, err := db.pool.Exec(db.t.Context(), query, args...); err != nil {
		db.t.Fatalf("%s: %v", query, err)
	}
}

func (db testDB) text(query string, args ...any) string {
	db.t.Helper()

	var value string
	if err := db.pool.QueryRow(db.t.Context(), query, args...).Scan(&value); err != nil {
		db.t.Fatalf("%s: %v", query, err)
	}
	return value
}

// paper is a document of User1 with two signers in the test database.
type paper struct {
	testDB
	service *Service
	id      string
	signers [2]string
	at      time.Time
}

func newPaper(t *testing.T, pool *pgxpool.Pool) *paper {
	t.Helper()

	p := &paper{
		testDB: testDB{t, pool}, service: New(pool, Options{}),
		at: time.Date(2026, 12, 30, 1, 30, 0, 123456789, time.FixedZone("UTC+3", 3*60*60)),
	}
	p.id = p.text(`INSERT INTO document (organization_id, created_by, title, locale) VALUES ($1, $2, 'Contract', 'en') RETURNING id::text`,
		testutil.User1.OrganizationID, testutil.User1.ID)
	for i, name := range []string{"Ann", "Bob"} {
		p.signers[i] = p.text(`INSERT INTO signer (document_id, role_id, position, name, delivery) VALUES ($1, $2, $3, $2, 'link') RETURNING id::text`,
			p.id, name, i+1)
	}
	p.add(EventDocumentCreated, "", nil)
	return p
}

// add writes an event one second after the one before.
func (p *paper) add(kind, signerID string, data any) Event {
	p.t.Helper()

	p.at = p.at.Add(time.Second)
	event, err := p.append(entry{Type: kind, SignerID: signerID, At: p.at, Actor: sender, Data: data})
	if err != nil {
		p.t.Fatalf("append %s: %v", kind, err)
	}
	return event
}

func (p *paper) append(e entry) (event Event, err error) {
	err = pgx.BeginFunc(p.t.Context(), p.pool, func(tx pgx.Tx) error {
		event, err = appendEvent(p.t.Context(), tx, testutil.User1.OrganizationID, p.id, e)
		return err
	})
	return event, err
}

// send is events 2 and 3.
func (p *paper) send() {
	p.t.Helper()

	p.exec(`UPDATE document SET status = 'sent', snapshot = $2::text::json, snapshot_sha256 = sha256(convert_to($2::text, 'UTF8')) WHERE id = $1`, p.id, formJSON)
	p.add(EventDocumentSent, "", sentData{SnapshotSHA256: hexSum(formJSON), Signers: []sentSigner{
		{ID: p.signers[0], RoleID: "Ann", Position: 1, Name: "Ann"},
		{ID: p.signers[1], RoleID: "Bob", Position: 2, Name: "Bob"},
	}})
	p.invite(0)
}

func (p *paper) invite(i int) {
	p.t.Helper()

	p.exec(`UPDATE signer SET status = 'invited' WHERE id = $1`, p.signers[i])
	p.add(EventSignerInvited, p.signers[i], nil)
}

// sign is two events.
func (p *paper) sign(i int) {
	p.t.Helper()

	p.add(EventSignerOpened, p.signers[i], nil)
	p.exec(`UPDATE signer SET status = 'signed', "values" = $2::text::json, values_sha256 = sha256(convert_to($2::text, 'UTF8')), consent = $3 WHERE id = $1`,
		p.signers[i], answersJSON, paperConsent)
	p.add(EventSignerSigned, p.signers[i], signedData{ValuesSHA256: hexSum(answersJSON), Consent: paperConsent})
}

// completed is a document with ten events:
//
//	1 created, 2 sent, 3 Ann invited, 4 Ann opened, 5 Ann signed, 6 Bob invited, 7 link for Bob,
//	8 Bob opened, 9 Bob signed, 10 completed
func completed(t *testing.T, pool *pgxpool.Pool) *paper {
	t.Helper()

	p := newPaper(t, pool)
	p.send()
	p.sign(0)
	p.invite(1)
	p.add(EventSignerLinkIssued, p.signers[1], nil)
	p.sign(1)
	p.exec(`UPDATE document SET status = 'completed' WHERE id = $1`, p.id)
	p.add(EventDocumentCompleted, "", nil)
	return p
}

// tamper changes the database past the application, as its administrator can: without triggers.
func (p *paper) tamper(query string, args ...any) {
	p.t.Helper()

	for _, table := range []string{"document", "document_event"} {
		p.exec(`ALTER TABLE ` + table + ` DISABLE TRIGGER USER`)
	}
	p.exec(query, args...)
}

func (p *paper) verify() ChainReport {
	p.t.Helper()

	report, err := p.service.VerifyChain(p.t.Context(), testutil.User1.OrganizationID, p.id)
	if err != nil {
		p.t.Fatalf("verify: %v", err)
	}
	return report
}

func (p *paper) wantBroken(at int, reason string) {
	p.t.Helper()

	if got := p.verify(); got.OK || got.BrokenAt != at || got.Reason != reason || got.Head != nil {
		p.t.Errorf("report = %+v, want a break at %d with %q", got, at, reason)
	}
}
