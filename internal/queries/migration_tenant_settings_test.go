package queries

import "testing"

func TestTenantUp_EmailTemplates(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.org("acme", "alice's account")
	db.emailTemplate("of the account", "alice's account", "")
	db.emailTemplate("of the organization", "", "acme")
	db.emailTemplate("of both", "alice's account", "acme")

	db.up()

	db.assertPairs("email templates", map[string]string{
		"of the account": "alice's account", "of the organization": "acme", "of both": "acme",
	}, `SELECT id::text, organization_id::text FROM email_template WHERE NOT is_system`)
	db.assertPairs("system templates with an organization", nil,
		`SELECT id::text, name FROM email_template WHERE is_system AND organization_id IS NOT NULL`)
}

func TestTenantUp_Favorites(t *testing.T) {
	db := newOldDB(t)
	db.person("alice")
	db.org("acme", "alice's account")
	db.template("t", "acme", "")
	add := func(name, template, user string) {
		db.exec(`INSERT INTO template_favorite (id, template_id, user_id) VALUES ($1, $2, $3)`, db.id(name), db.id(template), db.id(user))
	}
	add("good", "t", "alice")
	add("no user", "t", "gone")
	add("no template", "deleted", "alice")

	db.up()

	db.assertPairs("favorites", map[string]string{"good": "alice"}, `SELECT id::text, user_id::text FROM template_favorite`)
	db.exec(`DELETE FROM template WHERE id = $1`, db.id("t"))
	db.assertPairs("favorites of a deleted template", nil, `SELECT id::text, user_id::text FROM template_favorite`)
}

func TestTenantUp_Settings(t *testing.T) {
	const globalURL = "https://git.io/GeoLite2-City.mmdb" // from the migration 20260124000001
	tests := []struct {
		name     string
		accounts []string // settings of accounts, oldest first
		global   string   // global geolocation, "" keeps the seeded one
		want     map[string]string
	}{
		{"key wins over an older URL",
			[]string{`{"geolocation":{"download_url":"https://a"}}`, `{"geolocation":{"maxmind_license_key":"first","last_updated_at":"2026-01-02T00:00:00Z"}}`, `{"geolocation":{"maxmind_license_key":"second"}}`},
			"", map[string]string{"maxmind_license_key": "first", "last_updated_at": "2026-01-02T00:00:00Z", "download_url": globalURL}},
		{"URL without a key",
			[]string{`{"geolocation":{"download_url":"https://a"}}`},
			"", map[string]string{"download_url": "https://a"}},
		{"global key stays",
			[]string{`{"geolocation":{"maxmind_license_key":"account"}}`},
			`{"maxmind_license_key":"global"}`, map[string]string{"maxmind_license_key": "global"}},
		{"time of the last update only",
			[]string{`{"geolocation":{"last_updated_at":"2026-01-02T00:00:00Z","last_updated_source":"url"}}`, `{"geolocation":{"last_updated_at":"2026-01-01T00:00:00Z"}}`},
			"", map[string]string{"download_url": globalURL, "last_updated_at": "2026-01-02T00:00:00Z", "last_updated_source": "url"}},
		{"nothing to move", []string{`{}`, `null`, `[1]`, `{"geolocation":"text"}`}, "", map[string]string{"download_url": globalURL}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := newOldDB(t)
			for _, settings := range tt.accounts {
				db.account(settings)
				db.exec(`UPDATE account SET settings = $2 WHERE id = $1`, db.id(settings), settings)
			}
			if tt.global != "" {
				db.exec(`UPDATE setting SET value = $1 WHERE key = 'geolocation'`, tt.global)
			}

			db.up()

			db.assertPairs("global geolocation", tt.want, `SELECT v.key, v.value FROM setting s, jsonb_each_text(s.value) v WHERE s.key = 'geolocation'`)
			db.assertPairs("geolocation left in organizations", nil, `SELECT id::text, settings::text FROM organization WHERE settings ? 'geolocation'`)
		})
	}

	t.Run("brand", func(t *testing.T) {
		db := newOldDB(t)
		for _, settings := range []string{`{"branding": {"company_name": "Acme"}, "webhook": {"enabled": true}}`, `{"branding": null}`, `null`} {
			db.account(settings)
			db.exec(`UPDATE account SET settings = $2 WHERE id = $1`, db.id(settings), settings)
		}

		db.up()

		db.assertPairs("brands", map[string]string{`{"branding": {"company_name": "Acme"}, "webhook": {"enabled": true}}`: `{"company_name": "Acme"}`},
			`SELECT organization_id::text, settings::text FROM brand`)
		db.assertPairs("other settings", map[string]string{
			`{"branding": {"company_name": "Acme"}, "webhook": {"enabled": true}}`: `{"webhook": {"enabled": true}}`,
			`{"branding": null}`: `{"branding": null}`,
			`null`:               `null`,
		}, `SELECT id::text, settings::text FROM organization`)
	})
}
