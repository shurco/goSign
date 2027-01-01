package queries

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestTenantUp_SimpleAccount(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.folder("contracts", "alice's account")
	db.webhook("hook", "alice's account")
	db.apiKey("key", "alice's account")
	db.emailTemplate("letter", "alice's account", "")

	db.up()

	db.assertPairs("organizations", map[string]string{"alice's account": "alice"},
		`SELECT id::text, personal_user_id::text FROM organization`)
	db.assertPairs("organization data", map[string]string{"alice's account": "Europe/Riga ru 2026-01-01 00:00:01"},
		`SELECT name, concat_ws(' ', timezone, locale, created_at AT TIME ZONE current_setting('TimeZone')) FROM organization`)
	db.assertMembers("alice's account", map[string]string{"alice": "owner"})
	for table, row := range map[string]string{"template_folder": "contracts", "webhook": "hook", "api_key": "key"} {
		db.assertOwners(table, map[string]string{row: "alice's account"})
	}
	db.assertPairs("own email templates", map[string]string{"letter": "alice's account"},
		`SELECT id::text, organization_id::text FROM email_template WHERE NOT is_system`)
	db.assertPairs("last organization", map[string]string{"alice": ""},
		`SELECT id::text, last_organization_id::text FROM "user"`)
}

// Several people in one account share its data, and each gets a personal organization.
func TestTenantUp_SharedAccount(t *testing.T) {
	db := newOldDB(t)
	db.account("team")
	db.user("archived", "team")
	db.exec(`UPDATE "user" SET archived_at = now()`)
	db.user("bob", "team")
	db.user("carol", "team")

	db.up()

	db.assertMembers("team", map[string]string{"bob": "owner", "carol": "admin", "archived": "admin"})
	db.assertPairs("personal organizations", map[string]string{"bob": "team", "carol": "carol Test", "archived": "archived Test"},
		`SELECT personal_user_id::text, name FROM organization`)
	db.assertPairs("roles in the personal organizations", map[string]string{"bob": "owner", "carol": "owner", "archived": "owner"},
		`SELECT m.user_id::text, m.role FROM organization_member m JOIN organization o ON o.id = m.organization_id AND o.personal_user_id = m.user_id`)
	db.assertPairs("last organization", map[string]string{"bob": "", "carol": "team", "archived": "team"},
		`SELECT id::text, last_organization_id::text FROM "user"`)
}

func TestTenantUp_OnlyArchivedUsers(t *testing.T) {
	db := newOldDB(t)
	db.account("closed")
	db.user("first", "closed")
	db.user("second", "closed")
	db.exec(`UPDATE "user" SET archived_at = now()`)

	db.up()

	db.assertMembers("closed", map[string]string{"first": "owner", "second": "admin"})
}

func TestTenantUp_AccountWithoutUsers(t *testing.T) {
	db := newOldDB(t)
	db.account("robot")
	db.webhook("hook", "robot")
	db.apiKey("key", "robot")
	db.org("acme", "robot")
	db.member("acme", "robot", "owner")

	db.up()

	db.assertPairs("organizations", map[string]string{"robot": "", "acme": ""}, `SELECT id::text, personal_user_id::text FROM organization`)
	db.assertOwners("webhook", map[string]string{"hook": "robot"})
	db.assertOwners("api_key", map[string]string{"key": "robot"})
	db.assertMembers("robot", nil)
	db.assertMembers("acme", nil)
}

func TestTenantUp_Names(t *testing.T) {
	db := newOldDB(t)
	long := strings.Repeat("я", 300)
	db.account(long)
	db.person("alice")
	db.exec(`UPDATE account SET name = ' ' WHERE id = $1`, db.id("alice's account"))
	db.account("robot")
	db.exec(`UPDATE account SET name = '' WHERE id = $1`, db.id("robot"))

	db.up()

	db.assertPairs("names", map[string]string{long: long[:2*255], "alice's account": "alice@example.com", "robot": "Organization"},
		`SELECT id::text, name FROM organization`)
}

// An account that is a member of an organization stands for all of its people.
func TestTenantUp_Members(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.account("team")
	db.user("bob", "team")
	db.user("carol", "team")
	db.org("acme", "alice's account")
	db.member("acme", "alice's account", "owner")
	db.member("acme", "team", "viewer")

	db.up()

	db.assertMembers("acme", map[string]string{"alice": "owner", "bob": "viewer", "carol": "viewer"})
}

func TestTenantUp_OrgWithoutOwnerMember(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.person("bob")
	db.org("nobody", "alice's account")
	db.org("others", "alice's account")
	db.member("others", "bob's account", "admin")
	db.org("lower role", "alice's account")
	db.member("lower role", "alice's account", "viewer")

	db.up()

	db.assertMembers("nobody", map[string]string{"alice": "owner"})
	db.assertMembers("others", map[string]string{"alice": "owner", "bob": "admin"})
	db.assertMembers("lower role", map[string]string{"alice": "owner"})
}

func TestTenantUp_Invitations(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.person("bob")
	db.account("robot")
	db.org("acme", "alice's account")
	db.org("robotic", "robot")
	db.member("acme", "bob's account", "admin") // an invitation works while its inviter may give the role
	db.invitation("by bob", "acme", "bob's account")
	db.invitation("by robot", "acme", "robot")
	db.invitation("by nobody", "robotic", "robot")

	db.up()

	db.assertPairs("inviters", map[string]string{"by bob": "bob", "by robot": "alice"},
		`SELECT id::text, invited_by_id::text FROM organization_invitation`)

	sum := sha256.Sum256([]byte("by bob token"))
	db.assertPairs("stored token", map[string]string{"by bob": hex.EncodeToString(sum[:])},
		`SELECT id::text, token_hash FROM organization_invitation WHERE id = $1`, db.id("by bob"))
	db.assertPairs("rows with an open token", nil,
		`SELECT id::text, email FROM organization_invitation i WHERE to_jsonb(i)::text LIKE '% token%'`)

	invitation, err := NewOrganizationQueries(db.pool).GetOrganizationInvitation(t.Context(), "by bob token")
	if err != nil {
		t.Fatalf("invitation by the old link: %v", err)
	}
	if invitation.Email != "by bob@example.com" {
		t.Errorf("old link opens the invitation of %s", invitation.Email)
	}
}

// The old version kept the case of the address, and an organization could invite one person twice.
func TestTenantUp_InvitationsCase(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.org("acme", "alice's account")
	db.org("others", "alice's account")
	for _, invitation := range []struct{ name, org, email string }{
		{"first", "acme", "bob@example.com"}, {"newest", "acme", "Bob@Example.com"}, {"other", "others", "BOB@example.com"},
	} {
		db.invitation(invitation.name, invitation.org, "alice's account")
		db.exec(`UPDATE organization_invitation SET email = $2, created_at = $3 WHERE id = $1`, db.id(invitation.name), invitation.email, db.at())
	}

	db.up()

	db.assertPairs("addresses", map[string]string{"newest": "bob@example.com", "other": "bob@example.com"},
		`SELECT id::text, email FROM organization_invitation`)
	if want := "tenant migration: 1 older invitation(s) to the same address deleted"; !slices.Contains(db.warnings, want) {
		t.Errorf("warnings = %q, want %q", db.warnings, want)
	}
}

func TestTenantUp_SubmissionOwner(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.person("bob")
	db.account("team")
	db.user("carol", "team")
	db.user("dave", "team")
	db.org("acme", "alice's account")
	db.member("acme", "alice's account", "owner")
	db.template("t", "acme", "")
	db.submission("by a member", "t", "alice")
	db.submission("by a stranger", "t", "bob")
	db.submission("by a stranger with a shared account", "t", "dave")
	db.submission("without author", "t", "")

	db.up()

	db.assertOwners("submission", map[string]string{
		"by a member":    "acme",
		"by a stranger":  "bob's account",
		"without author": "acme",
		// The webhooks of the account got its events, so the account keeps the document.
		"by a stranger with a shared account": "team",
	})
}

// The migration must not look like an edit: lists are sorted by updated_at.
func TestTenantUp_KeepsUpdatedAt(t *testing.T) {
	db := newOldDB(t)
	seedAllCases(db)
	const times = `
		SELECT id::text, updated_at::text FROM template UNION ALL
		SELECT id::text, updated_at::text FROM submission UNION ALL
		SELECT id::text, updated_at::text FROM "user"`
	before := db.pairs(times)

	db.up()
	db.assertPairs("updated_at after up", before, times)
	db.down()
	db.assertPairs("updated_at after down", before, times)

	db.up()
	db.exec(`UPDATE template SET name = 'new name'`)
	if changed := db.pairs(times); maps.Equal(before, changed) {
		t.Error("the trigger for updated_at is off after the migration")
	}
}

func TestTenantUp_CollisionStops(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.org("alice's account", "alice's account") // the same name gives the same id
	schema, counts := db.pairs(schemaObjects), db.pairs(countRows)

	_, err := db.goose.UpTo(t.Context(), tenant)

	if err == nil || !strings.Contains(err.Error(), db.id("alice's account").(string)) {
		t.Errorf("err = %v, want one with the id", err)
	}
	db.assertPairs("schema", schema, schemaObjects)
	db.assertCounts(counts, nil)
}
