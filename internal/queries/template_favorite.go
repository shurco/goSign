package queries

import (
	"context"
)

// AddTemplateFavorite adds a template of the organization to the user's favorites
func (q *TemplateQueries) AddTemplateFavorite(ctx context.Context, orgID, templateID, userID string) error {
	// DO UPDATE changes nothing, but counts the row of a template that is already a favorite.
	return changeOne(ctx, q.Pool, `
		INSERT INTO "template_favorite" ("template_id", "user_id")
		SELECT "id", $3 FROM "template"
		WHERE "id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL
		ON CONFLICT ("template_id", "user_id") DO UPDATE SET "user_id" = EXCLUDED."user_id"
	`, templateID, orgID, userID)
}

// RemoveTemplateFavorite removes a template of the organization from the user's favorites.
// It is no error if the template was not a favorite.
func (q *TemplateQueries) RemoveTemplateFavorite(ctx context.Context, orgID, templateID, userID string) error {
	return changeOne(ctx, q.Pool, `
		WITH own AS (
			SELECT "id" FROM "template" WHERE "id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL
		), removed AS (
			DELETE FROM "template_favorite" WHERE "template_id" IN (SELECT "id" FROM own) AND "user_id" = $3
		)
		SELECT 1 FROM own
	`, templateID, orgID, userID)
}
