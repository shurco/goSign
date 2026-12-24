package queries

import (
	"context"
	"database/sql"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/logging"
)

// CreateTemplateFolder creates a new template folder in the organization
func (q *TemplateQueries) CreateTemplateFolder(ctx context.Context, orgID string, folder *models.TemplateFolder) error {
	folder.OrganizationID = orgID
	return q.changeOne(ctx, `
		INSERT INTO "template_folder" ("id", "name", "organization_id", "created_at", "updated_at")
		VALUES ($1, $2, $3, $4, $5)
	`, folder.ID, folder.Name, orgID, folder.CreatedAt, folder.UpdatedAt)
}

// GetTemplateFolders returns the template folders of the organization
func (q *TemplateQueries) GetTemplateFolders(ctx context.Context, orgID string) ([]models.TemplateFolder, error) {
	query := `
		SELECT 
			tf."id", 
			tf."name", 
			NULL::uuid as "parent_id",
			tf."organization_id",
			tf."created_at", 
			tf."updated_at"
		FROM "template_folder" tf
		WHERE tf."organization_id" = $1 AND tf."archived_at" IS NULL
		ORDER BY tf."name" ASC
	`

	rows, err := q.Query(ctx, query, orgID)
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
			&folder.OrganizationID,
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

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return folders, nil
}

// UpdateTemplateFolder renames a template folder of the organization
func (q *TemplateQueries) UpdateTemplateFolder(ctx context.Context, orgID, folderID, name string) error {
	return q.changeOne(ctx, `
		UPDATE "template_folder"
		SET "name" = $3, "updated_at" = NOW()
		WHERE "id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL
	`, folderID, orgID, name)
}

// DeleteTemplateFolder deletes a template folder of the organization. The foreign key moves its
// templates to the root.
func (q *TemplateQueries) DeleteTemplateFolder(ctx context.Context, orgID, folderID string) error {
	return q.changeOne(ctx, `
		DELETE FROM "template_folder" WHERE "id" = $1 AND "organization_id" = $2
	`, folderID, orgID)
}

// MoveTemplateToFolder moves a template to another folder of the organization, or to the root if
// folderID is empty. It gives pgx.ErrNoRows if the organization has no such template or folder.
func (q *TemplateQueries) MoveTemplateToFolder(ctx context.Context, orgID, templateID, folderID string) error {
	return q.changeOne(ctx, `
		UPDATE "template"
		SET "folder_id" = NULLIF($3, '')::uuid, "updated_at" = NOW()
		WHERE "id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL
		AND ($3 = '' OR EXISTS (
			SELECT 1 FROM "template_folder" tf
			WHERE tf."id" = NULLIF($3, '')::uuid AND tf."organization_id" = $2 AND tf."archived_at" IS NULL
		))
	`, templateID, orgID, folderID)
}
