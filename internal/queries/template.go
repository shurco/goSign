package queries

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/models"
)

// TemplateQueries is ...
type TemplateQueries struct {
	*pgxpool.Pool
}

// StoredTemplate is a template with its form.
type StoredTemplate struct {
	*models.Template
	Content  docform.Form `json:"content"`
	Revision int64        `json:"revision"`
}

// Template returns a template of the organization that is not archived.
// Like every query here, it gives pgx.ErrNoRows if the organization has no such object.
func (q *TemplateQueries) Template(ctx context.Context, orgID, id string) (*StoredTemplate, error) {
	template := &models.Template{}
	stored := &StoredTemplate{Template: template}

	// template info
	query := `
		SELECT
			"template"."id",
			"template"."organization_id",
			"template"."slug",
			"template"."name",
			"template"."folder_id",
			"template"."content",
			"template"."revision",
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
		&stored.Content,
		&stored.Revision,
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

	stored.Content.Title = template.Name // the column has the name
	pages := make([]string, len(stored.Content.Pages))
	for i, page := range stored.Content.Pages {
		pages[i] = page.FileID
	}
	if template.Documents, err = NewFileQueries(q.Pool).PageDocuments(ctx, orgID, pages); err != nil {
		return nil, err
	}

	return stored, nil
}

// ReserveTemplate lets no other transaction make the template with this id until tx ends, and tells
// whether it is there already, also an archived one.
func (q *TemplateQueries) ReserveTemplate(ctx context.Context, orgID string, tx pgx.Tx, id string) (exists bool, err error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, orgID+"template/"+id); err != nil {
		return false, err
	}
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM template WHERE id = $1 AND organization_id = $2)`, id, orgID).Scan(&exists)
	return exists, err
}

// CreateTemplate creates a new template with the form in the organization.
func (q *TemplateQueries) CreateTemplate(ctx context.Context, orgID string, template *models.Template, content docform.Form) error {
	return q.InsertTemplate(ctx, orgID, q.Pool, template, content)
}

// InsertTemplate is CreateTemplate through db, which can be a transaction. If the id is taken, it
// stores nothing: a repeated request has made the template already, see internal/idempotency.
func (q *TemplateQueries) InsertTemplate(ctx context.Context, orgID string, db Querier, template *models.Template, content docform.Form) error {
	template.OrganizationID = orgID
	query := `
		INSERT INTO "template" (
			"id", "slug", "name", "source", "folder_id", "organization_id", "content",
			"category", "tags", "is_favorite", "preview_image_id", "settings",
			"created_at", "updated_at"
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT ("id") DO NOTHING
	`

	// Handle UUID fields - convert empty strings to nil
	var folderID any
	if template.FolderID != "" {
		folderID = template.FolderID
	} else {
		folderID = nil
	}

	_, err := db.Exec(ctx, query,
		template.ID,
		template.Slug,
		template.Name,
		template.Source,
		folderID,
		template.OrganizationID,
		content,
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
