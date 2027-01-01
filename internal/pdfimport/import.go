// Package pdfimport makes the pages of a template from an uploaded PDF file: it checks the file,
// cleans it, cuts it into pages, draws their pictures and stores everything.
package pdfimport

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	pdfMIME  = "application/pdf"
	jpegMIME = "image/jpeg"

	maxWaiting = 4 // uploads that wait for the one before them
	maxWait    = 2 * time.Minute
)

// ErrBusy means that the file was not read, because others are before it.
var ErrBusy = webutil.NewError(fiber.StatusServiceUnavailable, webutil.CodeRateLimited, "The server is busy with other files. Try again in a minute")

// Importer imports PDF files into templates.
type Importer struct {
	pool      *pgxpool.Pool
	templates *queries.TemplateQueries
	store     *files.Store
	engine    *engine.Engine
	// picturesLimit is maxPicturesSize, tests lower it.
	picturesLimit int64
	// slot lets one import run at a time, from its work on the file to its commit. The file and
	// its pages wait in memory, and the engine alone lets the work of several files mix. The public
	// check of files takes it too.
	slot chan struct{}
	// line has the uploads that wait for the slot.
	line chan struct{}
}

// New creates an importer. slot has room for one: whoever is in it may have a large file in memory.
func New(pool *pgxpool.Pool, store *files.Store, e *engine.Engine, slot chan struct{}) *Importer {
	return &Importer{
		pool: pool, templates: &queries.TemplateQueries{Pool: pool}, store: store, engine: e, picturesLimit: maxPicturesSize,
		slot: slot, line: make(chan struct{}, maxWaiting),
	}
}

// turn waits until nobody else works on a large file, or gives ErrBusy. The caller calls done when its import has ended.
func (i *Importer) turn(ctx context.Context) (done func(), err error) {
	select {
	case i.line <- struct{}{}:
		defer func() { <-i.line }()
	default:
		return nil, ErrBusy
	}
	wait, cancel := context.WithTimeout(ctx, maxWait)
	defer cancel()
	select {
	case i.slot <- struct{}{}:
		return func() { <-i.slot }, nil
	case <-wait.Done():
		return nil, cmp.Or(ctx.Err(), ErrBusy)
	}
}

// Upload brings the file into memory. That happens only when its import has its turn: the uploads that wait
// are on the disk or small.
type Upload func() ([]byte, error)

// Create stores t as a new template of the organization with the pages of the file and the fields of its
// form and its tags. t has the name and the settings. An error leaves no template.
func (i *Importer) Create(ctx context.Context, orgID string, t *models.Template, file Upload) (Report, error) {
	c := newCollector(everything, docform.MaxFields, nil)
	return i.run(ctx, orgID, []Upload{file}, once{}, c, func(tx pgx.Tx, _ document, added []docform.Page, fields Imported) error {
		content := docform.Form{Version: docform.Version, Pages: added}
		fields.Assign(&content)
		return i.templates.InsertTemplate(ctx, orgID, tx, t, content)
	})
}

// Import sets the pages of a template of the organization, or with add puts them behind its pages. The
// fields of the file go to their signers; those on replaced pages go with their pages.
// pgx.ErrNoRows if the organization has no such template. An error changes nothing.
func (i *Importer) Import(ctx context.Context, orgID, templateID string, file Upload, add bool) (Report, error) {
	// A foreign template answers before the work on the file.
	t, err := i.templates.Template(ctx, orgID, templateID)
	if err != nil {
		return Report{}, err
	}
	kept := t.Content
	if !add {
		kept.SetPages(nil) // only fields without a place stay
	}
	c := newCollector(everything, room(kept), kept.Roles)
	return i.run(ctx, orgID, []Upload{file}, once{}, c, func(tx pgx.Tx, d document, added []docform.Page, fields Imported) error {
		// The row is locked, so of two people who add pages at the same time neither loses any.
		content, err := i.templates.LockTemplateContent(ctx, orgID, tx, templateID)
		if err != nil {
			return err
		}
		if add {
			if err := fits(ctx, tx, orgID, content.Pages, d); err != nil {
				return err
			}
			added = append(content.Pages, added...)
		}
		content.SetPages(added)
		fields.Assign(&content)
		return i.templates.SaveTemplateContent(ctx, orgID, tx, templateID, content)
	})
}

// AddPages stores the pages of the file for a template of the organization and returns them with its
// fields, which belong to no signer yet. The template does not change: its next save adds both. It
// refuses a file whose pages have no room in the template. pgx.ErrNoRows if the organization has no such
// template.
func (i *Importer) AddPages(ctx context.Context, orgID, templateID string, file Upload) (pages []docform.Page, fields Imported, report Report, err error) {
	t, err := i.templates.Template(ctx, orgID, templateID)
	if err != nil {
		return nil, Imported{}, Report{}, err
	}
	c := newCollector(everything, room(t.Content), t.Content.Roles)
	report, err = i.run(ctx, orgID, []Upload{file}, once{}, c, func(tx pgx.Tx, d document, added []docform.Page, found Imported) error {
		content, err := i.templates.LockTemplateContent(ctx, orgID, tx, templateID)
		if err != nil {
			return err
		}
		pages, fields = added, found
		return fits(ctx, tx, orgID, content.Pages, d)
	})
	if err != nil {
		return nil, Imported{}, Report{}, err
	}
	return pages, fields, report, nil
}

// Pages stores the files as the pages of one document and calls use, with the pages of all files in their
// order and at most room fields of them, which options chooses, in the transaction that adds their rows. The
// fields belong to no signer yet, see Imported.Assign. An error of use leaves no rows and no files.
//
// key names the document and its kind of owner, and the ids of the stored files follow from it: an attempt
// after a crash writes over the bytes that the one before it has left. So two attempts must never write at
// the same time. lock runs first in the transaction, waits for whoever else makes this document and tells that it is made:
// then nothing is stored and use is not called.
func (i *Importer) Pages(ctx context.Context, orgID, key string, uploads []Upload, options Options, room int, lock func(pgx.Tx) (done bool, err error), use func(pgx.Tx, []docform.Page, Imported) error) (Report, error) {
	c := newCollector(options, room, nil)
	return i.run(ctx, orgID, uploads, once{key, lock}, c, func(tx pgx.Tx, _ document, added []docform.Page, fields Imported) error {
		return use(tx, added, fields)
	})
}

// once is what keeps a repeated request from storing the files of a document again. It is empty for a
// template, whose files get random ids.
type once struct {
	key  string
	lock func(pgx.Tx) (done bool, err error)
}

// fileID is the id of the n-th file of a kind for the key, or empty for a random one.
func (o once) fileID(orgID, kind string, n int) string {
	if o.key == "" {
		return ""
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s/%s/%s/%d", orgID, o.key, kind, n))
	return uuid.UUID(sum[:16]).String()
}

// saveRow saves the template with the new pages and fields, or checks that it can take them.
type saveRow func(tx pgx.Tx, d document, added []docform.Page, fields Imported) error

// run does the whole import when its turn comes. c gathers the fields of the files.
func (i *Importer) run(ctx context.Context, orgID string, uploads []Upload, o once, c *collector, row saveRow) (Report, error) {
	done, err := i.turn(ctx)
	if err != nil {
		return Report{}, err
	}
	defer done()
	disk, remove, err := i.store.Temp()
	if err != nil {
		return Report{}, fmt.Errorf("pdfimport: a file for the pictures: %w", err)
	}
	defer remove()
	pictures := &album{file: disk, left: i.picturesLimit}
	var d document
	for _, upload := range uploads {
		more, err := i.read(ctx, upload, pictures, c)
		if err != nil {
			return Report{}, err
		}
		if err := d.add(more); err != nil {
			return Report{}, err
		}
	}
	if err := c.refusal(); err != nil {
		return Report{}, err
	}
	if err := i.write(ctx, orgID, d, c, o, row); err != nil {
		return Report{}, err
	}
	return Report{Warnings: d.warnings, Summary: c.summary()}, nil
}

// write stores the files of the document and then calls row, which saves what has the new pages, all in
// one transaction. An error leaves no rows and no files.
func (i *Importer) write(ctx context.Context, orgID string, d document, c *collector, o once, row saveRow) error {
	var stored []files.File
	discard := func(db queries.Querier, err error) error {
		for _, f := range stored {
			err = errors.Join(err, i.store.DiscardWith(ctx, db, f))
		}
		stored = nil
		return err
	}
	committing := false
	err := pgx.BeginFunc(ctx, i.pool, func(tx pgx.Tx) error {
		if o.lock != nil {
			if done, err := o.lock(tx); done || err != nil {
				return err
			}
		}
		// A savepoint: after a failure the bytes go while the lock of o is still held, so that no other attempt
		// has written them again.
		if err := pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error {
			added, err := i.put(ctx, tx, orgID, d, o, &stored)
			if err != nil {
				return err
			}
			return row(tx, d, added, c.imported(added))
		}); err != nil {
			return discard(tx, err)
		}
		committing = true
		return nil
	})
	if err == nil {
		return nil
	}
	// Without an answer to the commit the rows may be there, and then the files must stay.
	if _, refused := errors.AsType[*pgconn.PgError](err); !committing || refused {
		err = discard(i.pool, err)
	}
	return err
}

// put stores the sources, the pages and their pictures, and appends to stored every file that it has written.
func (i *Importer) put(ctx context.Context, tx pgx.Tx, orgID string, d document, o once, stored *[]files.File) ([]docform.Page, error) {
	count := map[string]int{}
	put := func(in files.In) (files.File, error) {
		in.OrgID, in.ID = orgID, o.fileID(orgID, in.Kind, count[in.Kind])
		count[in.Kind]++
		f, err := i.store.Put(ctx, tx, in)
		if err != nil {
			return files.File{}, err
		}
		*stored = append(*stored, f)
		return f, nil
	}
	for _, source := range d.sources {
		if _, err := put(files.In{Kind: files.KindSource, MIME: pdfMIME, Data: source}); err != nil {
			return nil, err
		}
	}
	added := make([]docform.Page, len(d.pages))
	for n, p := range d.pages {
		single, err := put(files.In{Kind: files.KindPage, MIME: pdfMIME, Data: p.pdf, Width: p.size.W, Height: p.size.H})
		if err != nil {
			return nil, err
		}
		for kind, pic := range map[string]picture{files.KindPreview: p.preview, files.KindThumb: p.thumb} {
			data, err := d.pictures.read(pic)
			if err != nil {
				return nil, err
			}
			if _, err := put(files.In{Kind: kind, ParentID: single.ID, MIME: jpegMIME, Data: data, Width: float64(pic.w), Height: float64(pic.h)}); err != nil {
				return nil, err
			}
		}
		// No name: the screens say "Page 1" in the language of the reader
		added[n] = docform.Page{ID: single.ID, FileID: single.ID, SHA256: hex.EncodeToString(single.SHA256)}
	}
	return added, nil
}
