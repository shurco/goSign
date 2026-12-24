package queries

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/logging"
)

// AddTemplateFavorite adds template to user's favorites
func (q *TemplateQueries) AddTemplateFavorite(ctx context.Context, templateID, userID string) error {
	query := `
		INSERT INTO "template_favorite" ("id", "template_id", "user_id", "created_at")
		VALUES ($1, $2, $3, $4)
		ON CONFLICT ("template_id", "user_id") DO NOTHING
	`
	_, err := q.Exec(ctx, query, uuid.New().String(), templateID, userID, time.Now())
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	return nil
}

// RemoveTemplateFavorite removes template from user's favorites
func (q *TemplateQueries) RemoveTemplateFavorite(ctx context.Context, templateID, userID string) error {
	query := `DELETE FROM "template_favorite" WHERE "template_id" = $1 AND "user_id" = $2`
	_, err := q.Exec(ctx, query, templateID, userID)
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	return nil
}

// GetUserFavoriteTemplates returns user's favorite templates
func (q *TemplateQueries) GetUserFavoriteTemplates(ctx context.Context, userID string, limit, offset int) ([]models.Template, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	query := `
		SELECT
			"template"."id",
			"template"."slug",
			"template"."name",
			"template"."description",
			"template"."category",
			"template"."tags",
			"template"."is_favorite",
			"template"."preview_image_id",
			"template"."created_at",
			"template"."updated_at"
		FROM "template"
		INNER JOIN "template_favorite" ON "template"."id" = "template_favorite"."template_id"
		WHERE "template_favorite"."user_id" = $1
		AND "template"."archived_at" IS NULL
		ORDER BY "template_favorite"."created_at" DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := q.Query(ctx, query, userID, limit, offset)
	if err != nil {
		logging.Log.Err(err)
		return nil, err
	}
	defer rows.Close()

	var templates []models.Template
	for rows.Next() {
		var template models.Template
		err := rows.Scan(
			&template.ID,
			&template.Slug,
			&template.Name,
			&template.Description,
			&template.Category,
			&template.Tags,
			&template.IsFavorite,
			&template.PreviewImageID,
			&template.CreatedAt,
			&template.UpdatedAt,
		)
		if err != nil {
			logging.Log.Err(err)
			return nil, err
		}

		// For favorites, always set is_favorite to true
		template.IsFavorite = true

		templates = append(templates, template)
	}

	return templates, nil
}
