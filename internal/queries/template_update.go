package queries

import (
	"context"
	"encoding/hex"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
)

var (
	// ErrTemplateChanged means that somebody has changed the template since its revision was read.
	ErrTemplateChanged = errors.New("queries: the template has changed")
	// ErrForeignPage means that a form has a page that is not one of the organization.
	ErrForeignPage = errors.New("queries: the page does not belong to the organization")
)

// ownTemplate picks a template $1 of the organization $2 that is not archived.
const ownTemplate = `"id" = $1 AND "organization_id" = $2 AND "archived_at" IS NULL`

// UpdateTemplateContent sets the name and the form of a template, those that are not nil, and returns the new
// revision. With a revision other than 0 the template must still have it, else the error is ErrTemplateChanged
// and nothing changes. A form with a page of another organization is ErrForeignPage: the finished PDF is made
// of these pages. The hashes of the pages in content are replaced by those of the files.
func (q *TemplateQueries) UpdateTemplateContent(ctx context.Context, orgID, id string, name *string, content *docform.Form, revision int64) (int64, error) {
	// A foreign template answers before anything is said about the pages.
	if err := q.templateExists(ctx, orgID, id); err != nil {
		return 0, err
	}
	if content != nil {
		if err := q.ownPages(ctx, orgID, content.Pages); err != nil {
			return 0, err
		}
	}

	var next int64
	err := q.QueryRow(ctx, `
		UPDATE "template"
		SET "name" = COALESCE($3, "name"), "content" = COALESCE($4, "content"), "revision" = "revision" + 1, "updated_at" = NOW()
		WHERE `+ownTemplate+` AND ($5::bigint = 0 OR "revision" = $5)
		RETURNING "revision"
	`, id, orgID, name, content, revision).Scan(&next)
	if errors.Is(err, pgx.ErrNoRows) { // changed, or archived while the statement was waiting for its row
		if err := q.templateExists(ctx, orgID, id); err != nil {
			return 0, err
		}
		return 0, ErrTemplateChanged
	}
	return next, err
}

func (q *TemplateQueries) templateExists(ctx context.Context, orgID, id string) error {
	var found int
	return q.QueryRow(ctx, `SELECT 1 FROM "template" WHERE `+ownTemplate, id, orgID).Scan(&found)
}

// ownPages checks that every page is a page of the organization and writes the hash of its file into it.
func (q *TemplateQueries) ownPages(ctx context.Context, orgID string, pages []docform.Page) error {
	ids := make([]string, len(pages))
	for i, page := range pages {
		ids[i] = page.FileID
	}
	files, err := NewFileQueries(q.Pool).Pages(ctx, orgID, ids)
	if err != nil {
		return err
	}
	for i := range pages {
		file, found := files[pages[i].FileID]
		if !found {
			return ErrForeignPage
		}
		pages[i].SHA256 = hex.EncodeToString(file.SHA256)
	}
	return nil
}

// SetTemplateCategory sets the category of a template, nil for none. It is not a part of the form, so the
// revision stays.
func (q *TemplateQueries) SetTemplateCategory(ctx context.Context, orgID, id string, category *string) error {
	return changeOne(ctx, q.Pool, `
		UPDATE "template" SET "category" = $3, "updated_at" = NOW() WHERE `+ownTemplate, id, orgID, category)
}

// LockTemplateContent returns the form of a template and keeps its row until the transaction db ends.
func (q *TemplateQueries) LockTemplateContent(ctx context.Context, orgID string, db Querier, id string) (content docform.Form, err error) {
	err = db.QueryRow(ctx, `SELECT "content" FROM "template" WHERE `+ownTemplate+` FOR UPDATE`, id, orgID).Scan(&content)
	return content, err
}

// SaveTemplateContent sets the form of a template through db. The caller vouches for its pages: unlike
// UpdateTemplateContent, it does not check that they are pages of the organization.
func (q *TemplateQueries) SaveTemplateContent(ctx context.Context, orgID string, db Querier, id string, content docform.Form) error {
	return changeOne(ctx, db, `
		UPDATE "template" SET "content" = $3, "revision" = "revision" + 1, "updated_at" = NOW()
		WHERE `+ownTemplate, id, orgID, content)
}
