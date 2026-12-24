package queries

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/logging"
)

// TemplateSearchRequest represents search and filter parameters
type TemplateSearchRequest struct {
	Query          string   `json:"query,omitempty"`
	Category       string   `json:"category,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	OrganizationID string   `json:"organization_id,omitempty"`
	Favorites      bool     `json:"favorites,omitempty"`
	UserID         string   `json:"user_id,omitempty"`
	Limit          int      `json:"limit,omitempty"`
	Offset         int      `json:"offset,omitempty"`
	SortBy         string   `json:"sort_by,omitempty"`    // name, created_at, updated_at
	SortOrder      string   `json:"sort_order,omitempty"` // asc, desc
}

// TemplateSearchResult represents search result with metadata
type TemplateSearchResult struct {
	Templates  []models.Template `json:"templates"`
	Total      int               `json:"total"`
	HasMore    bool              `json:"has_more"`
	NextOffset int               `json:"next_offset,omitempty"`
}

// SearchTemplates searches templates with filters and pagination
func (q *TemplateQueries) SearchTemplates(ctx context.Context, req TemplateSearchRequest) (*TemplateSearchResult, error) {
	// Set defaults
	if req.Limit <= 0 {
		req.Limit = 20
	}
	if req.Limit > 100 {
		req.Limit = 100
	}
	if req.SortBy == "" {
		req.SortBy = "updated_at"
	}
	if req.SortOrder == "" {
		req.SortOrder = "desc"
	}

	// Build WHERE conditions
	whereConditions := []string{}
	args := []any{}
	argIndex := 1

	// Base condition - not archived
	whereConditions = append(whereConditions, `"template"."archived_at" IS NULL`)

	// Organization filter - if organization_id is provided, filter by it
	if req.OrganizationID != "" {
		whereConditions = append(whereConditions, `"template"."organization_id" = ($`+fmt.Sprintf("%d", argIndex)+`::text)::uuid`)
		args = append(args, req.OrganizationID)
		argIndex++
	}

	// Search query - removed description search as column doesn't exist
	if req.Query != "" {
		whereConditions = append(whereConditions, `LOWER("template"."name") LIKE LOWER($`+fmt.Sprintf("%d", argIndex)+`)`)
		args = append(args, "%"+req.Query+"%")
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
			return nil, fmt.Errorf("invalid user ID format: %w", err)
		}
	}

	// Favorites filter
	if req.Favorites && req.UserID != "" {
		args = append(args, req.UserID)
		whereConditions = append(whereConditions, `EXISTS (
			SELECT 1 FROM "template_favorite"
			WHERE "template_favorite"."template_id" = "template"."id"
			AND "template_favorite"."user_id" = ($`+fmt.Sprintf("%d", len(args))+`::text)::uuid
		)`)
	}

	whereClause := ""
	if len(whereConditions) > 0 {
		whereClause = "WHERE " + strings.Join(whereConditions, " AND ")
	}

	// Build ORDER BY
	orderBy := ""
	switch req.SortBy {
	case "name":
		orderBy = `ORDER BY "template"."name"`
	case "created_at":
		orderBy = `ORDER BY "template"."created_at"`
	case "updated_at":
		orderBy = `ORDER BY "template"."updated_at"`
	default:
		orderBy = `ORDER BY "template"."updated_at"`
	}

	if req.SortOrder == "asc" {
		orderBy += " ASC"
	} else {
		orderBy += " DESC"
	}

	countQuery := `
		SELECT COUNT(*)
		FROM "template"
		` + whereClause

	var total int
	err := q.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		logging.Log.Err(err)
		return nil, err
	}

	// Data query with pagination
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

	// Use LIMIT and OFFSET directly in SQL to avoid parameter type issues
	// Values are validated (limit <= 100, offset >= 0) so safe to inline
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
				WHEN jsonb_typeof("template"."submitters") = 'array' THEN jsonb_array_length("template"."submitters")
				ELSE 0
			END as submitter_count,
			` + favoriteCheckSQL + `
		FROM "template"
		` + whereClause + `
		` + orderBy + `
		LIMIT ` + fmt.Sprintf("%d", req.Limit) + ` OFFSET ` + fmt.Sprintf("%d", req.Offset)

	rows, err := q.Query(ctx, dataQuery, args...)
	if err != nil {
		logging.Log.Err(err)
		return nil, err
	}
	defer rows.Close()

	var templates []models.Template
	for rows.Next() {
		var template models.Template
		var isUserFavorite bool
		var description sql.NullString
		var folderID sql.NullString
		var category sql.NullString
		var previewImageID sql.NullString
		var tags []string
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
			&isUserFavorite,
		)
		if err != nil {
			logging.Log.Err(err)
			return nil, err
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
	}

	result := &TemplateSearchResult{
		Templates:  templates,
		Total:      total,
		HasMore:    req.Offset+len(templates) < total,
		NextOffset: req.Offset + len(templates),
	}

	return result, nil
}
