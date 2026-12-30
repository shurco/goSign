package queries

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
)

// TemplateQueries is ...
type TemplateQueries struct {
	*pgxpool.Pool
}

// Template returns a template of the organization that is not archived.
// Like every query here, it gives pgx.ErrNoRows if the organization has no such object.
func (q *TemplateQueries) Template(ctx context.Context, orgID, id string) (*models.Template, error) {
	template := &models.Template{}

	// template info
	query := `
		SELECT
			"template"."id",
			"template"."organization_id",
			"template"."slug",
			"template"."name",
			"template"."folder_id",
			"template"."submitters",
			"template"."fields",
			"template"."schema",
			"template"."created_at",
			"template"."updated_at"
		FROM "template"
		WHERE "template"."id" = $1 AND "template"."organization_id" = $2 AND "template"."archived_at" IS NULL
	`
	var folderID sql.NullString
	err := q.QueryRow(ctx, query, id, orgID).Scan(
		&template.ID,
		&template.OrganizationID,
		&template.Slug,
		&template.Name,
		&folderID,
		&template.Submitters,
		&template.Fields,
		&template.Schema,
		&template.CreatedAt,
		&template.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	// Set folder_id (handle NULL)
	if folderID.Valid {
		template.FolderID = folderID.String
	} else {
		template.FolderID = "" // Empty string for null folder_id
	}

	pages := make([]string, len(template.Schema))
	for i, page := range template.Schema {
		pages[i] = page.AttachmentID
	}
	if template.Documents, err = NewFileQueries(q.Pool).PageDocuments(ctx, orgID, pages); err != nil {
		return nil, err
	}

	return template, nil
}

// CreateTemplate creates a new template in the organization
func (q *TemplateQueries) CreateTemplate(ctx context.Context, orgID string, template *models.Template) error {
	return q.InsertTemplate(ctx, orgID, q.Pool, template)
}

// InsertTemplate is CreateTemplate through db, which can be a transaction.
func (q *TemplateQueries) InsertTemplate(ctx context.Context, orgID string, db Querier, template *models.Template) error {
	template.OrganizationID = orgID
	query := `
		INSERT INTO "template" (
			"id", "slug", "name", "source", "folder_id", "organization_id", "submitters", "fields", "schema",
			"category", "tags", "is_favorite", "preview_image_id", "settings",
			"created_at", "updated_at"
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
	`

	// Handle UUID fields - convert empty strings to nil
	var folderID any
	if template.FolderID != "" {
		folderID = template.FolderID
	} else {
		folderID = nil
	}

	// Ensure nil slices are converted to empty arrays to avoid NULL in database
	submitters := template.Submitters
	if submitters == nil {
		submitters = []models.Submitter{}
	}
	fields := template.Fields
	if fields == nil {
		fields = []models.Field{}
	}
	schema := template.Schema
	if schema == nil {
		schema = []models.Schema{}
	}

	_, err := db.Exec(ctx, query,
		template.ID,
		template.Slug,
		template.Name,
		template.Source,
		folderID,
		template.OrganizationID,
		submitters,
		fields,
		schema,
		template.Category,
		template.Tags,
		template.IsFavorite,
		template.PreviewImageID,
		template.Settings,
		template.CreatedAt,
		template.UpdatedAt,
	)
	return err
}

// ArchiveTemplate deletes a template of the organization for its users. The row and the files stay:
// the documents that were made from the template need them.
func (q *TemplateQueries) ArchiveTemplate(ctx context.Context, orgID, id string) error {
	return changeOne(ctx, q.Pool, `
		UPDATE "template" SET "archived_at" = NOW()
		WHERE "id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL
	`, id, orgID)
}
