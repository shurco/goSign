package queries

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/shurco/gosign/internal/models"
)

// LockTemplateSchema returns the pages of a template and keeps its row until the transaction db ends.
func (q *TemplateQueries) LockTemplateSchema(ctx context.Context, orgID string, db Querier, templateID string) (schema []models.Schema, err error) {
	err = db.QueryRow(ctx, `
		SELECT "schema" FROM "template"
		WHERE "id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL
		FOR UPDATE
	`, templateID, orgID).Scan(&schema)
	return schema, err
}

// UpdateTemplateSchema sets the pages of a template through db. The caller vouches for them: unlike
// UpdateTemplatePatch, it does not check that they are pages of the organization.
func (q *TemplateQueries) UpdateTemplateSchema(ctx context.Context, orgID string, db Querier, templateID string, schema []models.Schema) error {
	return changeOne(ctx, db, `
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

// ErrForeignAttachment means that a schema has a page that is not one of the organization.
var ErrForeignAttachment = errors.New("queries: the page does not belong to the organization")

// ownPagesSQL is true if every page of the new schema in the given parameter is a page of the
// organization in $2. The finished PDF is made of these pages, so another id would put a page of
// somebody else into it.
const ownPagesSQL = `NOT EXISTS (
	SELECT 1 FROM jsonb_array_elements($%d::jsonb) page
	WHERE COALESCE(page->>'attachment_id', '') NOT IN (
		SELECT "id"::text FROM "file" WHERE "organization_id" = $2 AND "kind" = 'page'
	)
)`

// UpdateTemplatePatch updates only the provided template fields (name, category, schema, fields, submitters).
// Always updates updated_at. It gives ErrForeignAttachment if the schema has a page of another organization.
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

	// The template is found, but not updated, if its pages do not pass or if it was archived while
	// the statement was waiting for its row.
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
	if updated {
		return nil
	}
	if _, err := q.Template(ctx, orgID, templateID); err != nil {
		return err
	}
	return ErrForeignAttachment
}
