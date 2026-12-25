package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
)

// TemplateCloner copies templates together with the files of their pages.
type TemplateCloner struct {
	TemplateQueries *queries.TemplateQueries
	PagesDir        string // lc_pages/{attachment_id} has the files of a page
}

// CloneTemplate makes a copy of a template of the organization that shares nothing with it. The
// files are copied first, so a copy that is in the database is complete. An error leaves no rows
// and no files, unless the connection broke and nobody can tell if the copy is stored: then its
// files stay. pgx.ErrNoRows means that the organization has no such template.
func (c *TemplateCloner) CloneTemplate(ctx context.Context, orgID, id, name string) (*models.Template, error) {
	template, err := c.TemplateQueries.Template(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	template.ID, template.Slug, template.Name = uuid.New().String(), uuid.New().String(), name
	pages := renewPages(template)

	if err := c.copyPages(pages); err != nil {
		return nil, fmt.Errorf("copy the pages of template %s: %w", id, errors.Join(err, c.removeCopies(pages)))
	}
	saveErr := c.TemplateQueries.CopyTemplate(ctx, orgID, id, template, pages)

	// Also after an error: a connection can break when the copy is stored already.
	stored, readErr := c.TemplateQueries.Template(context.WithoutCancel(ctx), orgID, template.ID)
	if readErr == nil {
		return stored, nil
	}
	// Here the copy is certainly not stored. The error of the read is left out: "no rows" about the
	// copy would read as "no such template".
	if saveErr != nil && (errors.Is(readErr, pgx.ErrNoRows) || errors.Is(saveErr, pgx.ErrNoRows) || pgconn.SafeToRetry(saveErr)) {
		return nil, fmt.Errorf("copy template %s: %w", id, errors.Join(saveErr, c.removeCopies(pages)))
	}
	return nil, fmt.Errorf("copy template %s: %w", id, errors.Join(saveErr, readErr))
}

// renewPages gives every page of the template a new id, in the schema and in the areas of the
// fields. It returns the new ids of the pages in the schema by the old ones.
func renewPages(template *models.Template) map[string]string {
	ids := map[string]string{}
	renew := func(id *string) {
		if ids[*id] == "" {
			ids[*id] = uuid.New().String()
		}
		*id = ids[*id]
	}

	for i := range template.Schema {
		renew(&template.Schema[i].AttachmentID)
	}
	pages := maps.Clone(ids)
	// A field can also lie on a page that was removed from the template. Such a page has no copy.
	for _, field := range template.Fields {
		for _, area := range field.Areas {
			if area != nil && area.AttachmentID != "" {
				renew(&area.AttachmentID)
			}
		}
	}
	return pages
}

// copyPages copies the folder of every page. The keys of pages are the old ids, the values the new ones.
func (c *TemplateCloner) copyPages(pages map[string]string) error {
	if len(pages) == 0 {
		return nil
	}
	dir, err := os.OpenRoot(c.PagesDir)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()

	for from, to := range pages {
		if err := copyPage(dir, from, to); err != nil {
			return err
		}
	}
	return nil
}

func (c *TemplateCloner) removeCopies(pages map[string]string) error {
	var errs []error
	for _, id := range pages {
		errs = append(errs, os.RemoveAll(filepath.Join(c.PagesDir, id)))
	}
	return errors.Join(errs...)
}

// copyPage copies the folder of a page. The old id comes from the schema of a template, so it
// must be a UUID, and nothing but folders and regular files is copied: a link could lead to the
// files of somebody else.
func copyPage(dir *os.Root, from, to string) error {
	if id, err := uuid.Parse(from); err != nil || id.String() != from {
		return fmt.Errorf("%q is not the id of a page", from)
	}
	if info, err := dir.Lstat(from); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", from)
	}

	return fs.WalkDir(dir.FS(), from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := to + strings.TrimPrefix(path, from)
		if entry.IsDir() {
			return dir.Mkdir(target, 0o755)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		data, err := dir.ReadFile(path)
		if err != nil {
			return err
		}
		return dir.WriteFile(target, data, 0o644)
	})
}
