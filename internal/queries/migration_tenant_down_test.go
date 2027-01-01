package queries

import (
	"testing"

	"github.com/shurco/firmisto/internal/models"
)

// seedAllCases fills an old database with every case of the migration.
func seedAllCases(db *oldDB) {
	db.person("alice")
	db.exec(`UPDATE "user" SET role = $1`, models.UserRoleAdmin)
	db.account("team")
	db.user("bob", "team")
	db.user("carol", "team")
	db.person("dave")
	db.account("robot")
	db.exec(`UPDATE account SET settings = '{"branding": {"company_name": "Team"}, "webhook": {"enabled": true}}' WHERE id = $1`, db.id("team"))

	db.org("acme", "alice's account")
	db.member("acme", "alice's account", "owner")
	db.member("acme", "team", "member")
	db.org("no members", "dave's account")
	db.org("robotic", "robot")
	db.member("robotic", "robot", "owner")

	db.folder("alice folder", "alice's account")
	db.folder("team folder", "team")
	db.folder("robot folder", "robot")
	db.webhook("team hook", "team")
	db.webhook("robot hook", "robot")
	db.apiKey("dave key", "dave's account")
	db.apiKey("robot key", "robot")
	db.emailTemplate("team letter", "team", "")
	db.emailTemplate("acme letter", "", "acme")
	db.invitation("by alice", "acme", "alice's account")
	db.invitation("by robot", "robotic", "robot")

	db.template("in acme", "acme", "")
	db.template("in acme, folder of alice", "acme", "alice folder")
	db.template("in acme, folder of the robot", "acme", "robot folder")
	db.template("in the team folder", "", "team folder")
	db.template("sent by carol", "", "")
	db.template("of nobody", "", "")
	db.template("of a missing organization", "never existed", "")

	db.submission("alice in acme", "in acme", "alice")
	db.submission("carol in acme", "in acme", "carol")
	db.submission("dave in acme", "in acme", "dave")
	db.submission("nobody in acme", "in acme", "")
	db.submission("by carol", "sent by carol", "carol")
	db.submission("by alice, no organization", "sent by carol", "alice")

	db.exec(`INSERT INTO template_favorite (id, template_id, user_id) VALUES ($1, $2, $3)`,
		db.id("favorite"), db.id("of nobody"), db.id("dave"))
	db.exec(`INSERT INTO branding_asset (id, account_id, type, file_path, mime_type) VALUES ($1, $2, 'logo', 'logo.png', 'image/png')`,
		db.id("logo"), db.id("team"))
	db.exec(`INSERT INTO custom_domain (id, account_id, domain) VALUES ($1, $2, 'example.com')`, db.id("domain"), db.id("team"))
}

func assertAllCases(db *oldDB) {
	db.t.Helper()

	db.assertMembers("alice's account", map[string]string{"alice": "owner"})
	db.assertMembers("team", map[string]string{"bob": "owner", "carol": "admin"})
	db.assertMembers("dave's account", map[string]string{"dave": "owner"})
	db.assertMembers("robot", nil)
	db.assertMembers("acme", map[string]string{"alice": "owner", "bob": "member", "carol": "member"})
	db.assertMembers("no members", map[string]string{"dave": "owner"})
	db.assertMembers("robotic", nil)

	db.assertOwners("template", map[string]string{
		"in acme": "acme", "in acme, folder of alice": "acme", "in acme, folder of the robot": "acme",
		"in the team folder": "team", "sent by carol": "team",
		"of nobody": "ownerless", "of a missing organization": "ownerless",
	})
	db.assertOwners("submission", map[string]string{
		"alice in acme": "acme", "carol in acme": "acme", "dave in acme": "dave's account", "nobody in acme": "acme",
		"by carol": "team", "by alice, no organization": "alice's account",
	})
	db.assertPairs("folders", map[string]string{
		"alice folder of alice's account": "1", "alice folder of acme": "1", "team folder of team": "1",
		"robot folder of robot": "1", "robot folder of acme": "1",
	}, `SELECT f.name || ' of ' || o.name, count(*)::text FROM template_folder f JOIN organization o ON o.id = f.organization_id GROUP BY 1`)
	db.assertOwners("webhook", map[string]string{"team hook": "team", "robot hook": "robot"})
	db.assertOwners("api_key", map[string]string{"dave key": "dave's account", "robot key": "robot"})
	db.assertPairs("email templates", map[string]string{"team letter": "team", "acme letter": "acme"},
		`SELECT id::text, organization_id::text FROM email_template WHERE NOT is_system`)
	db.assertOwners("organization_invitation", map[string]string{"by alice": "acme"})
	db.assertOwners("branding_asset", map[string]string{"logo": "team"})
	db.assertOwners("custom_domain", map[string]string{"domain": "team"})
	db.assertPairs("brands", map[string]string{"team": `{"company_name": "Team"}`}, `SELECT organization_id::text, settings::text FROM brand`)
	db.assertPairs("favorites", map[string]string{"favorite": "dave"}, `SELECT id::text, user_id::text FROM template_favorite`)
}

func TestTenant_AllCases(t *testing.T) {
	db := newOldDB(t)
	seedAllCases(db)
	counts, schema := db.pairs(countRows), db.pairs(schemaObjects)

	db.up()
	assertAllCases(db)
	db.assertCounts(counts, map[string]string{
		"account": "", "legacy_account": "4", "legacy_user_account": "4", "legacy_template_folder": "2", "brand": "1",
		"organization":            "9",  // 3, 4 accounts, the personal one of carol, the ownerless one
		"organization_member":     "10", // acme 3, "no members" 1, people of the accounts 4, carol 1, ownerless 1
		"template_folder":         "5",
		"organization_invitation": "1",
	})

	db.down()
	db.assertOldSchema(schema)
	db.assertCounts(counts, map[string]string{
		"account":                 "6", // the personal organization of carol, an owner for "robotic"
		"organization_member":     "3", // "no members" got its owner, the robot in "robotic" is gone
		"template_folder":         "5", // Restored of the team, the copy of the robot folder
		"organization_invitation": "1",
	})
	db.assertPairs("accounts of users", map[string]string{"alice": "alice's account", "bob": "team", "carol": "team", "dave": "dave's account"},
		`SELECT id::text, account_id::text FROM "user"`)
	db.assertPairs("owners", map[string]string{"acme": "alice's account", "no members": "dave's account"},
		`SELECT id::text, owner_id::text FROM organization WHERE name <> 'robotic'`)
	db.assertPairs("members of acme", map[string]string{"alice's account": "owner", "team": "member"},
		`SELECT user_id::text, role FROM organization_member WHERE organization_id = $1`, db.id("acme"))
	db.assertPairs("templates", map[string]string{
		"in acme": "acme, no folder", "in acme, folder of alice": "acme, alice folder",
		// The robot is not in acme, so its folder does not get the template back.
		"in acme, folder of the robot": "acme, robot folder",
		"in the team folder":           "no organization, team folder", "sent by carol": "no organization, Restored",
		"of nobody": "no organization, no folder", "of a missing organization": "no organization, no folder",
	}, `SELECT t.id::text, COALESCE(o.name, 'no organization') || ', ' || COALESCE(f.name, 'no folder')
		FROM template t LEFT JOIN organization o ON o.id = t.organization_id LEFT JOIN template_folder f ON f.id = t.folder_id`)
	db.assertPairs("settings of the team", map[string]string{"team": `{"webhook": {"enabled": true}, "branding": {"company_name": "Team"}}`},
		`SELECT id::text, settings::text FROM account WHERE settings <> '{}'`)
	for table, want := range map[string]map[string]string{
		"webhook":        {"team hook": "team", "robot hook": "robot"},
		"api_key":        {"dave key": "dave's account", "robot key": "robot"},
		"branding_asset": {"logo": "team"},
		"custom_domain":  {"domain": "team"},
	} {
		db.assertPairs(table, want, `SELECT id::text, account_id::text FROM `+table)
	}
	db.assertPairs("email templates", map[string]string{"team letter": "team", "acme letter": "acme"},
		`SELECT id::text, COALESCE(account_id, organization_id)::text FROM email_template WHERE NOT is_system`)

	db.up()
	db.assertPairs("templates after the second up", map[string]string{"sent by carol": "team", "of nobody": "ownerless", "in acme, folder of alice": "acme"},
		`SELECT id::text, organization_id::text FROM template WHERE name IN ('sent by carol', 'of nobody', 'in acme, folder of alice')`)
	db.assertMembers("acme", map[string]string{"alice": "owner", "bob": "member", "carol": "member"})
}

// Down works on data that the new version made.
func TestTenantDown_RoundTrip(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.folder("contracts", "alice's account")
	db.template("old", "", "contracts")
	schema := db.pairs(schemaObjects)

	db.up()
	users := NewUserQueries(db.pool)
	bob := createTestUser(t, users, "bob@example.com")
	var bobsOrg string
	if err := db.pool.QueryRow(t.Context(), `SELECT id FROM organization WHERE personal_user_id = $1`, bob.ID).Scan(&bobsOrg); err != nil {
		t.Fatalf("get the organization of bob: %v", err)
	}
	db.names[bob.ID], db.names[bobsOrg] = "bob", "bob's organization"
	db.exec(`INSERT INTO organization (id, name) VALUES ($1, 'acme')`, db.id("acme"))
	db.exec(`INSERT INTO organization_member (organization_id, user_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'owner')`,
		db.id("acme"), db.id("alice"), bob.ID)
	db.exec(`INSERT INTO organization (id, name) VALUES ($1, 'beta')`, db.id("beta"))
	db.exec(`INSERT INTO organization_member (organization_id, user_id, role) VALUES ($1, $2, 'owner')`, db.id("beta"), bob.ID)
	// Every organization may have an email template with the same name, and the name of a system one.
	db.exec(`INSERT INTO email_template (organization_id, name, content)
		SELECT o.id, n, 'text' FROM organization o, unnest(ARRAY['welcome', 'invitation']) AS n`)
	add := func(name, organization, folder any) {
		db.exec(`INSERT INTO template (id, name, slug, source, organization_id, folder_id) VALUES ($1, $2, $2, 'web', $3, $4)`,
			db.id(name.(string)), name, organization, folder)
	}
	db.exec(`INSERT INTO template_folder (id, name, organization_id) VALUES ($1, 'acme folder', $2)`, db.id("acme folder"), db.id("acme"))
	add("of bob", bobsOrg, nil)
	add("of acme", db.id("acme"), nil)
	add("in the acme folder", db.id("acme"), db.id("acme folder"))
	db.exec(`INSERT INTO webhook (id, organization_id, url, secret) VALUES ($1, $2, 'url', 'secret'), ($3, $4, 'url', 'secret')`,
		db.id("acme hook"), db.id("acme"), db.id("bob hook"), bobsOrg)
	db.exec(`INSERT INTO api_key (id, organization_id, name, key_hash) VALUES ($1, $2, 'key', 'hash')`, db.id("acme key"), db.id("acme"))
	db.exec(`INSERT INTO submission (id, template_id, organization_id, slug, source, submitters_order) VALUES ($1, $2, $3, 's', 'web', '0')`,
		db.id("document"), db.id("of acme"), db.id("acme"))

	db.down()

	db.assertOldSchema(schema)
	db.assertPairs("accounts of users", map[string]string{"alice": "alice's account", "bob": "bob's organization"},
		`SELECT id::text, account_id::text FROM "user"`)
	db.assertPairs("organizations", map[string]string{"acme": "bob's organization", "beta": "bob's organization"},
		`SELECT id::text, owner_id::text FROM organization`)
	db.assertPairs("members", map[string]string{"alice's account": "admin", "bob's organization": "owner"},
		`SELECT user_id::text, role FROM organization_member WHERE organization_id = $1`, db.id("acme"))
	db.assertPairs("email templates", map[string]string{"alice's account": "2", "bob's organization": "2", "acme": "2", "beta": "2"},
		`SELECT COALESCE(account_id, organization_id)::text, count(*)::text FROM email_template WHERE NOT is_system GROUP BY 1`)
	// A template without a folder and an organization was visible to everyone.
	db.assertPairs("templates", map[string]string{
		"old": "alice's account: contracts", "of bob": "bob's organization: Restored",
		"in the acme folder": "bob's organization: acme folder",
	}, `SELECT t.id::text, a.name || ': ' || f.name FROM template t JOIN template_folder f ON f.id = t.folder_id
		JOIN (SELECT id, CASE WHEN name = 'Test User' THEN 'bob''s organization' ELSE name END AS name FROM account) a ON a.id = f.account_id`)
	db.assertPairs("templates that everyone sees", nil, `SELECT id::text, name FROM template WHERE organization_id IS NULL AND folder_id IS NULL`)
	// Keys and webhooks of an organization must not open or watch the account of its owner.
	db.assertPairs("webhooks", map[string]string{"acme hook": "off", "bob hook": "on"},
		`SELECT id::text, CASE WHEN enabled THEN 'on' ELSE 'off' END FROM webhook`)
	db.assertPairs("keys", map[string]string{"acme key": "off"}, `SELECT id::text, CASE WHEN enabled THEN 'on' ELSE 'off' END FROM api_key`)

	counts := db.pairs(countRows)
	db.up()
	db.down()
	db.assertOldSchema(schema)
	db.assertCounts(counts, nil)
}

// A person who left the organization of an old account must not get it back.
func TestTenantDown_FormerMember(t *testing.T) {
	db := newOldDB(t)
	db.account("team")
	db.user("bob", "team")
	db.user("carol", "team")
	db.up()
	db.exec(`DELETE FROM organization_member WHERE organization_id = $1 AND user_id = $2`, db.id("team"), db.id("carol"))

	db.down()

	db.assertPairs("accounts of users", map[string]string{"bob": "team", "carol": "carol Test"},
		`SELECT u.id::text, a.name FROM "user" u JOIN account a ON a.id = u.account_id`)
}

// What the old schema cannot hold is counted in the log.
func TestTenantDown_Warning(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.person("bob")
	db.webhook("own hook", "alice's account")
	db.apiKey("own key", "alice's account")
	db.org("acme", "alice's account")
	db.org("beta", "alice's account")
	db.up()
	db.warnings = nil

	db.down()
	if len(db.warnings) > 0 {
		t.Errorf("warnings without a loss: %q", db.warnings)
	}

	db.up()
	db.exec(`UPDATE organization SET locale = 'ru' WHERE id = $1`, db.id("acme"))
	db.exec(`INSERT INTO organization_member (organization_id, user_id, role) VALUES ($1, $2, 'member')`, db.id("alice's account"), db.id("bob"))
	db.exec(`INSERT INTO brand (organization_id) VALUES ($1)`, db.id("beta"))
	db.exec(`INSERT INTO webhook (organization_id, url, secret, enabled) VALUES ($1, 'a', 's', true), ($1, 'b', 's', true), ($1, 'c', 's', false)`, db.id("acme"))
	db.exec(`INSERT INTO api_key (organization_id, name, key_hash) VALUES ($1, 'key', 'hash')`, db.id("beta"))
	db.warnings = nil

	db.down()
	want := "tenant rollback: no place in the old schema for 1 member(s) and 0 invitation(s) of personal organizations, " +
		"1 brand(s) of organizations and the timezone, locale or settings of 1 organization(s); " +
		"2 webhook(s) and 1 key(s) of organizations switched off"
	if len(db.warnings) != 1 || db.warnings[0] != want {
		t.Errorf("warnings = %q, want %q", db.warnings, want)
	}
}
