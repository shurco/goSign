package queries

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/pkg/logging"
)

// TemplateSearchRequest represents search and filter parameters
type TemplateSearchRequest struct {
	Query     string   `json:"query,omitempty"`
	Category  string   `json:"category,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	Favorites bool     `json:"favorites,omitempty"`
	UserID    string   `json:"user_id,omitempty"`
	Limit     int      `json:"limit,omitempty"`
	Cursor    string   `json:"cursor,omitempty"`     // next_cursor of the part before, with the same order
	SortBy    string   `json:"sort_by,omitempty"`    // name, created_at, updated_at
	SortOrder string   `json:"sort_order,omitempty"` // asc, desc
}

// SearchTemplates returns a part of the templates of the organization that match the filters, and
// the cursor of the next part. The error is ErrCursor for a cursor that is not one of this list.
func (q *TemplateQueries) SearchTemplates(ctx context.Context, orgID string, req TemplateSearchRequest) ([]models.Template, string, error) {
	// Set defaults
	if req.Limit <= 0 {
		req.Limit = 20
	}
	req.Limit = min(req.Limit, 100)
	// Both go into the text of the query, so nothing else passes.
	if req.SortBy != "name" && req.SortBy != "created_at" {
		req.SortBy = "updated_at"
	}
	if req.SortOrder != "asc" {
		req.SortOrder = "desc"
	}

	// Build WHERE conditions
	whereConditions := []string{`"template"."organization_id" = $1`, `"template"."archived_at" IS NULL`}
	args := []any{orgID}
	argIndex := 2

	// Part of the name. Not LIKE, where %, _ and \ of the user have a meaning of their own.
	if req.Query != "" {
		whereConditions = append(whereConditions, `strpos(LOWER("template"."name"), LOWER($`+fmt.Sprintf("%d", argIndex)+`)) > 0`)
		args = append(args, req.Query)
		argIndex++
	}

	// Category filter
	if req.Category != "" {
		whereConditions = append(whereConditions, `"template"."category" = $`+fmt.Sprintf("%d", argIndex))
		args = append(args, req.Category)
		argIndex++
	}

	// Tags filter (array contains)
	if len(req.Tags) > 0 {
		whereConditions = append(whereConditions, `"template"."tags" @> $`+fmt.Sprintf("%d", argIndex))
		args = append(args, req.Tags)
	}

	// Validate user ID format if provided
	if req.UserID != "" {
		if _, err := uuid.Parse(req.UserID); err != nil {
			logging.Log.Err(err).Str("user_id", req.UserID).Msg("Invalid user ID format")
			return nil, "", fmt.Errorf("invalid user ID format: %w", err)
		}
	}

	// Favorites filter; without a user the query fails instead of returning everything
	if req.Favorites {
		args = append(args, req.UserID)
		whereConditions = append(whereConditions, `EXISTS (
			SELECT 1 FROM "template_favorite"
			WHERE "template_favorite"."template_id" = "template"."id"
			AND "template_favorite"."user_id" = ($`+fmt.Sprintf("%d", len(args))+`::text)::uuid
		)`)
	}

	// The id makes the order of equal rows the same on every page.
	column := `"template"."` + req.SortBy + `"`
	// A time goes into a cursor as the wall clock of UTC, whatever zone the session has.
	sortValue := column + "::text"
	if req.SortBy != "name" {
		sortValue = "(" + column + " AT TIME ZONE 'UTC')::text"
	}
	direction, after := "DESC", "<"
	if req.SortOrder == "asc" {
		direction, after = "ASC", ">"
	}
	// The part begins after the last row of the one before, so a new template does not move the parts.
	if req.Cursor != "" {
		cursor, err := parseTemplateCursor(req.Cursor, req.SortBy, req.SortOrder)
		if err != nil {
			return nil, "", err
		}
		args = append(args, cursor.Value, cursor.ID)
		value := fmt.Sprintf("($%d::text)::timestamp AT TIME ZONE 'UTC'", len(args)-1)
		if req.SortBy == "name" {
			value = fmt.Sprintf("($%d::text)", len(args)-1)
		}
		whereConditions = append(whereConditions, fmt.Sprintf(`(%s, "template"."id") %s (%s, ($%d::text)::uuid)`,
			column, after, value, len(args)))
	}

	whereClause := "WHERE " + strings.Join(whereConditions, " AND ")
	orderBy := "ORDER BY " + column + " " + direction + `, "template"."id" ` + direction

	// Data query
	// Check if template is in user's favorites using EXISTS
	var favoriteCheckSQL string
	if req.UserID != "" {
		args = append(args, req.UserID)
		favoriteCheckSQL = `EXISTS (
			SELECT 1 FROM "template_favorite"
			WHERE "template_favorite"."template_id" = "template"."id"
			AND "template_favorite"."user_id" = ($` + fmt.Sprintf("%d", len(args)) + `::text)::uuid
		) as is_user_favorite`
	} else {
		// If no user ID, favorites are always false
		favoriteCheckSQL = "false as is_user_favorite"
	}

	// LIMIT is in the text of the query to avoid parameter type issues, it is at most 100. One row more
	// than the part tells whether the list goes on.
	dataQuery := `
		SELECT
			"template"."id",
			"template"."slug",
			"template"."name",
			NULL as description,
			"template"."folder_id",
			"template"."category",
			"template"."tags",
			"template"."is_favorite",
			"template"."preview_image_id",
			"template"."created_at",
			"template"."updated_at",
			CASE
				WHEN jsonb_typeof("template"."content"->'roles') = 'array' THEN jsonb_array_length("template"."content"->'roles')
				ELSE 0
			END as submitter_count,
			(SELECT count(*)::int FROM document WHERE document.template_id = "template"."id") as usage_count,
			` + favoriteCheckSQL + `,
			` + sortValue + `
		FROM "template"
		` + whereClause + `
		` + orderBy + `
		LIMIT ` + fmt.Sprintf("%d", req.Limit+1)

	rows, err := q.Query(ctx, dataQuery, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	templates := []models.Template{}
	sortValues := []string{}
	for rows.Next() {
		var template models.Template
		var isUserFavorite bool
		var description sql.NullString
		var folderID sql.NullString
		var category sql.NullString
		var previewImageID sql.NullString
		var tags []string
		var value string
		err := rows.Scan(
			&template.ID,
			&template.Slug,
			&template.Name,
			&description,
			&folderID,
			&category,
			&tags,
			&template.IsFavorite,
			&previewImageID,
			&template.CreatedAt,
			&template.UpdatedAt,
			&template.SubmitterCount,
			&template.UsageCount,
			&isUserFavorite,
			&value,
		)
		if err != nil {
			return nil, "", err
		}

		// Set nullable fields
		if description.Valid {
			template.Description = description.String
		}
		if folderID.Valid {
			template.FolderID = folderID.String
		} else {
			template.FolderID = "" // Empty string for null folder_id
		}
		if category.Valid {
			template.Category = category.String
		}
		if previewImageID.Valid {
			template.PreviewImageID = previewImageID.String
		}
		template.Tags = tags

		// Override is_favorite with user-specific favorite status
		template.IsFavorite = isUserFavorite

		templates = append(templates, template)
		sortValues = append(sortValues, value)
	}

	if err := rows.Err(); err != nil {
		return nil, "", err
	}

	if len(templates) <= req.Limit {
		return templates, "", nil
	}
	last := req.Limit - 1
	next := templateCursor{SortBy: req.SortBy, Order: req.SortOrder, Value: sortValues[last], ID: templates[last].ID}.text()
	return templates[:req.Limit], next, nil
}
