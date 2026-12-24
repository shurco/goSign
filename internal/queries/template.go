package queries

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/logging"
)

// TemplateQueries is ...
type TemplateQueries struct {
	*pgxpool.Pool
}

// Template returns a template of the organization that is not archived.
// Like every query here, it gives pgx.ErrNoRows if the organization has no such object.
func (q *TemplateQueries) Template(ctx context.Context, orgID, id string) (*models.Template, error) {
	return q.loadTemplate(ctx, `
		FROM "template"
		WHERE "template"."id" = $1 AND "template"."organization_id" = $2 AND "template"."archived_at" IS NULL
	`, id, orgID)
}

// TemplateForSubmission returns the template of a document of the organization. The template
// itself may be archived or belong to another organization, as in documents from before the tenants.
func (q *TemplateQueries) TemplateForSubmission(ctx context.Context, orgID, submissionID string) (*models.Template, error) {
	return q.loadTemplate(ctx, `
		FROM "submission"
		JOIN "template" ON "template"."id" = "submission"."template_id"
		WHERE "submission"."id" = $1 AND "submission"."organization_id" = $2
	`, submissionID, orgID)
}

// loadTemplate reads the template that the FROM and WHERE parts of a query choose.
func (q *TemplateQueries) loadTemplate(ctx context.Context, source string, args ...any) (*models.Template, error) {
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
	` + source
	var folderID sql.NullString
	err := q.QueryRow(ctx, query, args...).Scan(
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
	rows, err := q.Query(ctx, query, template.ID)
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

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return template, nil
}

// CreateTemplate creates a new template in the organization
func (q *TemplateQueries) CreateTemplate(ctx context.Context, orgID string, template *models.Template) error {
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

// CreateStorageAttachment records a page of a template of the organization with its preview blob
func (q *TemplateQueries) CreateStorageAttachment(ctx context.Context, orgID, attachmentID, blobID, templateID string) error {
	return q.changeOne(ctx, `
		INSERT INTO "storage_attachment" ("id", "blob_id", "record_type", "record_id", "name", "service_name", "created_at")
		SELECT $1, $2, 'Template', "id", 'documents', 'disk', NOW()
		FROM "template"
		WHERE "id" = $3 AND "organization_id" = $4 AND "archived_at" IS NULL
	`, attachmentID, blobID, templateID, orgID)
}

// changeOne runs a statement that must find a row, else it gives pgx.ErrNoRows.
func (q *TemplateQueries) changeOne(ctx context.Context, query string, args ...any) error {
	tag, err := q.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// UpdateTemplateSchema sets the pages of a template. The caller vouches for them: unlike
// UpdateTemplatePatch, it accepts pages that the template did not have before.
func (q *TemplateQueries) UpdateTemplateSchema(ctx context.Context, orgID, templateID string, schema []models.Schema) error {
	return q.changeOne(ctx, `
		UPDATE "template"
		SET "schema" = $3, "updated_at" = NOW()
		WHERE "id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL
	`, templateID, orgID, schema)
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

// ErrForeignAttachment means that a schema has a page that never belonged to the template.
var ErrForeignAttachment = errors.New("queries: the page does not belong to the template")

// ownPagesSQL is true if every page of the new schema in the given parameter is already in the
// schema of the template or recorded as its file. The finished PDF is made of these pages, so
// another id would put a page of somebody else into it.
const ownPagesSQL = `NOT EXISTS (
	SELECT 1 FROM jsonb_array_elements($%d::jsonb) page
	WHERE NOT "template"."schema" @> jsonb_build_array(jsonb_build_object('attachment_id', page->'attachment_id'))
	AND NOT EXISTS (
		SELECT 1 FROM "storage_attachment" a
		WHERE a."record_type" = 'Template' AND a."record_id" = "template"."id" AND a."id"::text = page->>'attachment_id'
	)
)`

// UpdateTemplatePatch updates only the provided template fields (name, category, schema, fields, submitters).
// Always updates updated_at. It gives ErrForeignAttachment if the schema has a page of another template.
func (q *TemplateQueries) UpdateTemplatePatch(ctx context.Context, orgID, templateID string, patch TemplateUpdatePatch) error {
	const own = `"template"."id" = $1 AND "template"."organization_id" = $2 AND "template"."archived_at" IS NULL`
	where := own
	var setParts []string
	args := []any{templateID, orgID}
	argIndex := 3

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
		where += " AND " + fmt.Sprintf(ownPagesSQL, argIndex)
	}

	// Always update updated_at
	setParts = append(setParts, `"updated_at" = NOW()`)

	if len(setParts) == 1 { // only updated_at
		return fmt.Errorf("no fields to update")
	}

	// The template is found, but not updated, only if its pages do not pass.
	var updated bool
	err := q.QueryRow(ctx, `
		WITH updated AS (
			UPDATE "template" SET `+strings.Join(setParts, ", ")+` WHERE `+where+` RETURNING 1
		)
		SELECT EXISTS (SELECT 1 FROM updated) FROM "template" WHERE `+own,
		args...).Scan(&updated)
	if err != nil {
		return err
	}
	if !updated {
		return ErrForeignAttachment
	}
	return nil
}
