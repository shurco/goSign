package queries

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/logging"
)

// TemplateQueries is ...
type TemplateQueries struct {
	*pgxpool.Pool
}

// Template is ...
func (q *TemplateQueries) Template(ctx context.Context, id string) (*models.Template, error) {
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
		FROM
			"template"
		WHERE
			"template"."id" = $1
	`
	var folderID sql.NullString
	err := q.QueryRow(ctx, query, id).Scan(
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
		logging.Log.Err(err)
		return nil, err
	}

	// Set folder_id (handle NULL)
	if folderID.Valid {
		template.FolderID = folderID.String
	} else {
		template.FolderID = "" // Empty string for null folder_id
	}

	// documents list
	query = `
		SELECT
			"storage_attachment"."id",
			"storage_attachment"."service_name",
			jsonb_agg(
				jsonb_build_object(
					'id',
					storage_blob.id,
					'metadata',
					storage_blob.metadata,
					'filename',
					storage_blob.filename
				)
			) AS preview_images,
			storage_attachment.created_at
		FROM
			"storage_attachment"
			LEFT JOIN "storage_blob" ON "storage_attachment"."blob_id" = "storage_blob"."id"
		WHERE
			"storage_attachment"."record_type" = 'Template'
			AND "storage_attachment"."name" = 'documents'
			AND "storage_attachment"."record_id" = $1
		GROUP BY
			storage_attachment.id
	`
	rows, err := q.Query(ctx, query, id)
	if err != nil {
		logging.Log.Err(err)
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var serviceName string
		document := &models.Document{}
		previewImages := []models.PreviewImages{}
		err := rows.Scan(
			&document.ID,
			&serviceName,
			&previewImages,
			&document.CreatedAt,
		)
		if err != nil {
			logging.Log.Err(err)
			return nil, err
		}

		if serviceName == "disk" {
			// Relative URL: same-origin in production (backend serves the SPA) and
			// proxied by the Vite dev server. An absolute backend origin would be
			// blocked by helmet's Cross-Origin-Resource-Policy when the SPA runs
			// on a different origin (e.g. localhost:5173 in dev).
			document.URL = "/drive/pages"
		}

		if document.Metadata.Pdf.NumberOfPages == 0 {
			document.Metadata.Pdf.NumberOfPages = 1
		}
		document.PreviewImages = previewImages

		template.Documents = append(template.Documents, *document)
	}

	return template, nil
}

// CreateTemplate creates a new template
func (q *TemplateQueries) CreateTemplate(ctx context.Context, template *models.Template) error {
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

	_, err := q.Exec(ctx, query,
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

	if err != nil {
		logging.Log.Err(err)
		return err
	}

	return nil
}

// CreateStorageBlob creates a new storage_blob record
func (q *TemplateQueries) CreateStorageBlob(ctx context.Context, blobID, filename, contentType string, byteSize int64, metadata map[string]any) error {
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	query := `
		INSERT INTO "storage_blob" ("id", "filename", "content_type", "metadata", "byte_size")
		VALUES ($1, $2, $3, $4, $5)
	`
	_, err = q.Exec(ctx, query, blobID, filename, contentType, metadataJSON, byteSize)
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	return nil
}

// CreateStorageAttachment creates a new storage_attachment record
func (q *TemplateQueries) CreateStorageAttachment(ctx context.Context, attachmentID, blobID, recordType, recordID, name, serviceName string) error {
	query := `
		INSERT INTO "storage_attachment" ("id", "blob_id", "record_type", "record_id", "name", "service_name", "created_at")
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
	`
	_, err := q.Exec(ctx, query, attachmentID, blobID, recordType, recordID, name, serviceName)
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	return nil
}

// UpdateTemplateSchema updates the schema field of a template
func (q *TemplateQueries) UpdateTemplateSchema(ctx context.Context, templateID string, schema []models.Schema) error {
	schemaJSON, err := json.Marshal(schema)
	if err != nil {
		return fmt.Errorf("failed to marshal schema: %w", err)
	}

	query := `
		UPDATE "template"
		SET "schema" = $1, "updated_at" = NOW()
		WHERE "id" = $2
	`
	_, err = q.Exec(ctx, query, schemaJSON, templateID)
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	return nil
}

// TemplateUpdatePatch describes a partial update for the template record.
// Pointers are used to distinguish "field not provided" from "provided empty".
type TemplateUpdatePatch struct {
	Name             *string
	CategoryProvided bool
	// Category:
	// - CategoryProvided=false: don't touch DB column
	// - CategoryProvided=true and Category=nil: set to NULL
	// - CategoryProvided=true and Category!=nil: set to value
	Category   *string
	Submitters *[]models.Submitter
	Fields     *[]models.Field
	Schema     *[]models.Schema
}

// UpdateTemplatePatch updates only the provided template fields (name, category, schema, fields, submitters).
// Always updates updated_at.
func (q *TemplateQueries) UpdateTemplatePatch(ctx context.Context, templateID string, patch TemplateUpdatePatch) error {
	var setParts []string
	var args []any
	argIndex := 1

	if patch.Name != nil {
		setParts = append(setParts, fmt.Sprintf(`"name" = $%d`, argIndex))
		args = append(args, *patch.Name)
		argIndex++
	}

	if patch.CategoryProvided {
		if patch.Category == nil {
			setParts = append(setParts, `"category" = NULL`)
		} else {
			setParts = append(setParts, fmt.Sprintf(`"category" = $%d`, argIndex))
			args = append(args, *patch.Category)
			argIndex++
		}
	}

	if patch.Submitters != nil {
		setParts = append(setParts, fmt.Sprintf(`"submitters" = $%d`, argIndex))
		args = append(args, *patch.Submitters)
		argIndex++
	}

	if patch.Fields != nil {
		setParts = append(setParts, fmt.Sprintf(`"fields" = $%d`, argIndex))
		args = append(args, *patch.Fields)
		argIndex++
	}

	if patch.Schema != nil {
		setParts = append(setParts, fmt.Sprintf(`"schema" = $%d`, argIndex))
		args = append(args, *patch.Schema)
		argIndex++
	}

	// Always update updated_at
	setParts = append(setParts, `"updated_at" = NOW()`)

	if len(setParts) == 1 { // only updated_at
		return fmt.Errorf("no fields to update")
	}

	query := fmt.Sprintf(`
		UPDATE "template"
		SET %s
		WHERE "id" = $%d
	`, strings.Join(setParts, ", "), argIndex)
	args = append(args, templateID)

	_, err := q.Exec(ctx, query, args...)
	if err != nil {
		logging.Log.Err(err)
		return err
	}
	return nil
}

// UpdateTemplate updates template fields for callers that still pass a concrete models.Template.
// NOTE: This method cannot reliably distinguish omitted JSON fields from "empty" values,
// so it only updates a safe subset to avoid unintentionally wiping columns.
func (q *TemplateQueries) UpdateTemplate(ctx context.Context, templateID string, template *models.Template) error {
	patch := TemplateUpdatePatch{}
	if template.Name != "" {
		patch.Name = &template.Name
	}
	// Intentionally do NOT touch category/fields/submitters/schema here.
	// HTTP updates should use UpdateTemplatePatch via handler that can detect presence/null.
	return q.UpdateTemplatePatch(ctx, templateID, patch)
}
