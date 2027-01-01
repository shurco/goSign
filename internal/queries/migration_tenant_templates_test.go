package queries

import (
	"testing"

	"github.com/shurco/firmisto/internal/models"
)

func TestTenantUp_TemplateOwner(t *testing.T) {
	tests := []struct {
		name  string
		seed  func(db *oldDB)
		owner string
	}{
		{"organization", func(db *oldDB) { db.template("t", "acme", "") }, "acme"},
		{"folder", func(db *oldDB) { db.template("t", "", "bob's folder") }, "bob's account"},
		{"submissions", func(db *oldDB) {
			db.template("t", "", "")
			db.submission("without author", "t", "")
			db.submission("first", "t", "bob")
			db.submission("second", "t", "alice")
		}, "bob's account"},
		{"nobody", func(db *oldDB) { db.template("t", "", "") }, "ownerless"},
		{"missing organization", func(db *oldDB) { db.template("t", "never existed", "") }, "ownerless"},
		{"missing organization, folder", func(db *oldDB) { db.template("t", "never existed", "bob's folder") }, "bob's account"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := newOldDB(t)
			db.person("alice")
			db.person("bob")
			db.org("acme", "alice's account")
			db.folder("bob's folder", "bob's account")
			tt.seed(db)

			db.up()

			db.assertOwners("template", map[string]string{"t": tt.owner})
		})
	}

	t.Run("single tenant", func(t *testing.T) {
		db := newOldDB(t)
		db.account("robot")
		db.account("team")
		db.user("bob", "team")
		db.user("carol", "team") // the new personal organization of carol is not a second tenant
		db.template("t", "", "")

		db.up()

		db.assertOwners("template", map[string]string{"t": "team"})
	})
}

// The organization of templates without an owner belongs to the server administrators.
// Installations made before the first user became one may have none.
func TestTenantUp_OwnerlessTemplates(t *testing.T) {
	for _, tt := range []struct{ admin, owner string }{{"bob", "bob"}, {"", "alice"}} {
		t.Run("admin "+tt.admin, func(t *testing.T) {
			db := newOldDB(t)
			for _, name := range []string{"archived", "alice", "bob"} {
				db.person(name)
			}
			db.exec(`UPDATE "user" SET archived_at = now(), role = $2 WHERE id = $1`, db.id("archived"), models.UserRoleAdmin)
			db.exec(`UPDATE "user" SET role = $2 WHERE id = $1`, db.id(tt.admin), models.UserRoleAdmin)
			db.template("t", "", "")

			db.up()

			db.assertPairs("members", map[string]string{tt.owner: "owner"},
				`SELECT user_id::text, role FROM organization_member WHERE organization_id = $1`, ownerlessOrg)
		})
	}

	t.Run("not needed", func(t *testing.T) {
		db := newOldDB(t)
		db.person("alice")
		db.up()
		db.assertPairs("ownerless organization", nil, `SELECT id::text, name FROM organization WHERE id = $1`, ownerlessOrg)
	})
}

// A template of an organization may lie in the folder of a personal account.
func TestTenantUp_TemplateInPersonalFolder(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.org("acme", "alice's account")
	db.org("beta", "alice's account")
	db.folder("contracts", "alice's account")
	db.template("own", "", "contracts")
	db.template("acme 1", "acme", "contracts")
	db.template("acme 2", "acme", "contracts")
	db.template("beta 1", "beta", "contracts")

	db.up()

	db.assertOwners("template", map[string]string{"own": "alice's account", "acme 1": "acme", "acme 2": "acme", "beta 1": "beta"})
	db.assertPairs("folders of the templates", map[string]string{
		"own": "contracts of alice's account", "acme 1": "contracts of acme", "acme 2": "contracts of acme", "beta 1": "contracts of beta",
	}, `SELECT t.id::text, f.name || ' of ' || o.name FROM template t
		JOIN template_folder f ON f.id = t.folder_id JOIN organization o ON o.id = f.organization_id`)
	db.assertPairs("folders", map[string]string{"alice's account": "1", "acme": "1", "beta": "1"},
		`SELECT organization_id::text, count(*)::text FROM template_folder GROUP BY 1`)

	if _, err := db.pool.Exec(t.Context(), `UPDATE template SET folder_id = $2 WHERE id = $1`, db.id("acme 1"), db.id("contracts")); err == nil {
		t.Error("a template got a folder of another organization")
	}
	db.exec(`DELETE FROM template_folder WHERE id = $1`, db.id("contracts"))
	db.assertPairs("template of a deleted folder", map[string]string{"own": "alice's account"},
		`SELECT id::text, organization_id::text FROM template WHERE folder_id IS NULL`)
}

// The organization of templates without an owner stays after Down when it holds something else.
// The next Up finds it and goes on.
func TestTenantUp_OwnerlessOrganizationStayed(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.person("bob")
	db.exec(`UPDATE "user" SET role = $2 WHERE id = $1`, db.id("alice"), models.UserRoleAdmin)
	db.template("t", "", "")
	db.up()
	db.exec(`INSERT INTO organization_member (organization_id, user_id, role) VALUES ($1, $2, 'viewer')`, ownerlessOrg, db.id("bob"))
	db.exec(`INSERT INTO organization_invitation (id, organization_id, email, role, token_hash, expires_at, invited_by_id)
		VALUES ($1, $2, 'carol@example.com', 'member', 'hash', now() + interval '7 days', $3)`, db.id("invitation"), ownerlessOrg, db.id("alice"))
	db.exec(`INSERT INTO template_folder (id, name, organization_id) VALUES ($1, 'folder', $2)`, db.id("folder"), ownerlessOrg)
	db.exec(`UPDATE template SET folder_id = $1`, db.id("folder"))
	db.exec(`INSERT INTO email_template (id, organization_id, name, content) VALUES ($1, $2, 'letter', 'text')`, db.id("letter"), ownerlessOrg)

	db.down()
	// The old version cannot read an organization without a description.
	db.assertPairs("organizations after down", map[string]string{"ownerless": ""}, `SELECT id::text, description FROM organization WHERE description IS NOT NULL`)
	db.assertPairs("templates after down", map[string]string{"t": ""}, `SELECT id::text, concat(organization_id, folder_id) FROM template`)
	// An administrator of the server gets the role of an owner back.
	db.exec(`UPDATE organization_member SET role = 'viewer'`)

	db.up()
	db.assertPairs("members", map[string]string{"alice": "owner", "bob": "viewer"},
		`SELECT user_id::text, role FROM organization_member WHERE organization_id = $1`, ownerlessOrg)
	db.assertOwners("template", map[string]string{"t": "ownerless"})
	db.assertOwners("organization_invitation", map[string]string{"invitation": "ownerless"})
	db.assertPairs("email templates", map[string]string{"letter": "ownerless"},
		`SELECT id::text, organization_id::text FROM email_template WHERE NOT is_system`)
	db.down()
}
