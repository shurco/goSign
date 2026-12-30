package queries

import "context"

// CopyTemplate stores a copy of the template with sourceID under a new id, slug and name in the same
// organization and returns its id. The copy has the same pages, which belong to the organization and
// never change. pgx.ErrNoRows if the source is not there any more: the lock makes a copy wait for a
// running delete.
func (q *TemplateQueries) CopyTemplate(ctx context.Context, orgID, sourceID, name string) (id string, err error) {
	err = q.QueryRow(ctx, `
		INSERT INTO "template" (
			"id", "slug", "name", "schema", "fields", "submitters", "organization_id", "folder_id", "source",
			"category", "tags", "settings", "default_locale", "translations", "field_conditions"
		)
		SELECT
			gen_random_uuid(), gen_random_uuid()::text, $3, "schema", "fields", "submitters", "organization_id", "folder_id", "source",
			"category", "tags", "settings", "default_locale", "translations", "field_conditions"
		FROM "template"
		WHERE "id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL
		FOR SHARE
		RETURNING "id"
	`, sourceID, orgID, name).Scan(&id)
	return id, err
}
