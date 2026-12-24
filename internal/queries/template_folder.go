package queries

import (
	"context"
	"database/sql"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/logging"
)

// CreateTemplateFolder creates a new template folder in the user's organization
func (q *TemplateQueries) CreateTemplateFolder(ctx context.Context, userID string, folder *models.TemplateFolder) error {
	tag, err := q.Exec(ctx, `
		INSERT INTO "template_folder" ("id", "name", "organization_id", "created_at", "updated_at")
		SELECT $1, $2, `+homeOrganizationSQL+`, $3, $4
		FROM "user" u
		WHERE u."id" = NULLIF($5, '')::uuid
	`, folder.ID, folder.Name, folder.CreatedAt, folder.UpdatedAt, userID)
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// GetTemplateFolders returns user's template folders
func (q *TemplateQueries) GetTemplateFolders(ctx context.Context, userID string) ([]models.TemplateFolder, error) {
	query := `
		SELECT 
			tf."id", 
			tf."name", 
			NULL::uuid as "parent_id",
			tf."organization_id" as "user_id",
			tf."created_at", 
			tf."updated_at"
		FROM "template_folder" tf
		INNER JOIN "user" u ON tf."organization_id" = ` + homeOrganizationSQL + `
		WHERE u."id" = NULLIF($1, '')::uuid AND tf."archived_at" IS NULL
		ORDER BY tf."name" ASC
	`

	rows, err := q.Query(ctx, query, userID)
	if err != nil {
		logging.Log.Err(err)
		return nil, err
	}
	defer rows.Close()

	var folders []models.TemplateFolder
	for rows.Next() {
		var folder models.TemplateFolder
		var parentID sql.NullString
		err := rows.Scan(
			&folder.ID,
			&folder.Name,
			&parentID,
			&folder.UserID,
			&folder.CreatedAt,
			&folder.UpdatedAt,
		)
		if err != nil {
			logging.Log.Err(err)
			return nil, err
		}
		if parentID.Valid {
			folder.ParentID = &parentID.String
		}
		folders = append(folders, folder)
	}

	return folders, nil
}

// UpdateTemplateFolder updates a template folder
// userID is used to verify ownership via the user's organization
func (q *TemplateQueries) UpdateTemplateFolder(ctx context.Context, folderID, userID, name string, parentID *string) error {
	query := `
		UPDATE "template_folder" tf
		SET "name" = $1, "updated_at" = $2
		WHERE tf."id" = $3 
		AND EXISTS (
			SELECT 1 FROM "user" u 
			WHERE u."id" = NULLIF($4, '')::uuid AND tf."organization_id" = ` + homeOrganizationSQL + `
		)
	`
	_, err := q.Exec(ctx, query, name, time.Now(), folderID, userID)
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	return nil
}

// DeleteTemplateFolder deletes a template folder
// userID is used to verify ownership via the user's organization
func (q *TemplateQueries) DeleteTemplateFolder(ctx context.Context, folderID, userID string) error {
	query := `
		DELETE FROM "template_folder" tf
		WHERE tf."id" = $1 
		AND EXISTS (
			SELECT 1 FROM "user" u 
			WHERE u."id" = NULLIF($2, '')::uuid AND tf."organization_id" = ` + homeOrganizationSQL + `
		)
	`
	_, err := q.Exec(ctx, query, folderID, userID)
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	return nil
}

// MoveTemplateToFolder moves a template to a different folder
// userID is used to verify ownership via the user's organization
func (q *TemplateQueries) MoveTemplateToFolder(ctx context.Context, templateID, folderID, userID string) error {
	var args []any

	baseQuery := `
		UPDATE "template" t
		SET "folder_id" = $1, "updated_at" = $2
		WHERE t."id" = $3
	`

	// If moving to a folder, check that the folder is in the user's organization
	if folderID != "" {
		baseQuery += ` AND EXISTS (
			SELECT 1 FROM "template_folder" tf
			INNER JOIN "user" u ON tf."organization_id" = ` + homeOrganizationSQL + `
			WHERE tf."id" = $1::uuid AND u."id" = NULLIF($4, '')::uuid
		)`
		args = append(args, folderID, time.Now(), templateID, userID)
	} else {
		// Moving to root (no folder) - set folder_id to NULL
		// Note: folder_id is now nullable in the database schema
		args = append(args, nil, time.Now(), templateID)
	}

	_, err := q.Exec(ctx, baseQuery, args...)
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	return nil
}
