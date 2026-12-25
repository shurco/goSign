package queries

import (
	"context"

	"github.com/shurco/gosign/internal/models"
)

// CopyTemplate stores template as a copy of the template with sourceID in the same organization.
// The id, slug, name, pages, fields and signers come from template, the rest from the source. The
// new ids of the pages are in pages by the old ones; their previews are copied. It is one
// statement, so there is a full copy, or pgx.ErrNoRows if the source is not there any more.
func (q *TemplateQueries) CopyTemplate(ctx context.Context, orgID, sourceID string, template *models.Template, pages map[string]string) error {
	from, to := make([]string, 0, len(pages)), make([]string, 0, len(pages))
	for oldID, newID := range pages {
		from, to = append(from, oldID), append(to, newID)
	}

	return changeOne(ctx, q.Pool, `
		WITH copied AS (
			INSERT INTO "template" (
				"id", "slug", "name", "schema", "fields", "submitters", "organization_id", "folder_id", "source",
				"category", "tags", "settings", "default_locale", "translations", "field_conditions"
			)
			SELECT
				$3::uuid, $4, $5, $6::jsonb, $7::jsonb, $8::jsonb, "organization_id", "folder_id", "source",
				"category", "tags", "settings", "default_locale", "translations", "field_conditions"
			FROM "template"
			WHERE "id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL
			RETURNING "id"
		), page AS MATERIALIZED (
			SELECT p."new_id", gen_random_uuid() AS "blob_id", a."service_name", b."filename", b."content_type", b."metadata", b."byte_size"
			FROM unnest($9::uuid[], $10::uuid[]) AS p("old_id", "new_id")
			JOIN "storage_attachment" a ON a."id" = p."old_id"
				AND a."record_type" = 'Template' AND a."record_id" = $1 AND a."name" = 'documents'
			JOIN "storage_blob" b ON b."id" = a."blob_id"
		), blob AS (
			INSERT INTO "storage_blob" ("id", "filename", "content_type", "metadata", "byte_size")
			SELECT "blob_id", "filename", "content_type", "metadata", "byte_size" FROM page, copied
		), attachment AS (
			INSERT INTO "storage_attachment" ("id", "blob_id", "record_type", "record_id", "name", "service_name")
			SELECT page."new_id", page."blob_id", 'Template', copied."id", 'documents', page."service_name" FROM page, copied
		)
		SELECT 1 FROM copied
	`, sourceID, orgID, template.ID, template.Slug, template.Name, template.Schema, template.Fields, template.Submitters, from, to)
}
