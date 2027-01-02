package pdfimport

import (
	"context"
	"fmt"
	"math"
	"os"
	"slices"

	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/form"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/preview"
	"github.com/shurco/firmisto/pkg/pdf/verify"
)

const (
	previewDPI  = 150
	thumbWidth  = 200  // pixels, about
	pictureSide = 2500 // pixels of the longest side of a picture at most: a large page gets a lower dpi
	// The pictures of a file wait on the disk for the transaction. This is 2 MB for each of 500 pages. A page full
	// of text takes 0.8 MB, but noise can take more.
	maxPicturesSize = 1 << 30
)

// document is the uploaded files that passed the checks.
type document struct {
	sources  [][]byte
	pages    []picturedPage
	pictures *album   // of the pages
	size     int64    // of the files of the pages together
	warnings []string // what the file loses or may show wrong
}

// picturedPage is a page as its own file, with its pictures.
type picturedPage struct {
	pdf            []byte
	size           engine.Size // points
	preview, thumb picture
}

type picture struct {
	at   int64 // its place in the album
	size int
	w, h int // pixels
}

// album has the pictures of all pages one after another in a file, so that only one is in memory.
type album struct {
	file       *os.File
	used, left int64
}

func (a *album) add(data []byte) (at int64, err error) {
	at = a.used
	a.used += int64(len(data))
	if a.left -= int64(len(data)); a.left < 0 {
		return 0, errTooLarge
	}
	_, err = a.file.Write(data)
	return at, err
}

func (a *album) read(p picture) ([]byte, error) {
	data := make([]byte, p.size)
	_, err := a.file.ReadAt(data, p.at)
	return data, err
}

// add puts the pages of another file behind those of d. Together they have the limits of one.
func (d *document) add(more document) error {
	d.sources = append(d.sources, more.sources...)
	d.pages = append(d.pages, more.pages...)
	d.pictures = more.pictures
	d.size += more.size
	for _, warning := range more.warnings {
		if !slices.Contains(d.warnings, warning) {
			d.warnings = append(d.warnings, warning)
		}
	}
	switch {
	case len(d.pages) > files.MaxPages:
		return errTooManyPages
	case d.size > files.MaxPagesSize:
		return errTooLarge
	}
	return nil
}

// read does all the work of PDFium. It needs no database, so no transaction waits for it.
func (i *Importer) read(ctx context.Context, file Upload, pictures *album, c *collector) (document, error) {
	data, err := file()
	if err != nil {
		return document{}, err
	}
	d, err := i.split(ctx, data, pictures, c)
	if err != nil {
		return document{}, refused(err)
	}
	return d, nil
}

func (i *Importer) split(ctx context.Context, data []byte, pictures *album, c *collector) (document, error) {
	info, err := page.Inspect(ctx, i.engine, data)
	if err != nil {
		return document{}, err
	}
	if err := check(info); err != nil {
		return document{}, err
	}

	// The fields are read before the pages are made, which keep nothing of a form but its look.
	var fields []form.Field
	var tooMany bool
	if info.HasForm && c.options.Form {
		if fields, tooMany, err = i.formFields(ctx, data, c); err != nil {
			return document{}, err
		}
	}
	if err := i.checkValues(ctx, data, info, fields); err != nil {
		return document{}, err
	}
	c.addForm(fields)
	var find page.Finder // reads the tags while the pages are made
	if c.options.Tags {
		find = c.finder(info.Pages)
	}

	// The source is stored as it is: what a later version reads from its forms and texts, it can read then.
	normalized, covered, err := page.NormalizeErasing(ctx, i.engine, data, find, widgetsOf(fields)...)
	if err != nil {
		return document{}, err
	}
	// Damaged pictures and texts stay as they are. The check of the finished file refuses some of them, and
	// then the document gets no PDF after everybody has signed. So they are refused here.
	if err := verify.Sound(ctx, normalized); err != nil {
		return document{}, err
	}
	singles, err := page.Split(ctx, i.engine, normalized)
	if err != nil {
		return document{}, err
	}

	c.pages += len(singles)
	d := document{sources: [][]byte{data}, pictures: pictures}
	for _, single := range singles {
		d.size += int64(len(single))
	}
	if d.size > files.MaxPagesSize {
		return document{}, errTooLarge
	}
	if d.pages, err = i.drawPages(ctx, singles, info.Pages, pictures); err != nil {
		return document{}, err
	}

	if info.HasLinks {
		d.warnings = append(d.warnings, "links_removed")
	}
	if info.LooseFonts {
		d.warnings = append(d.warnings, "fonts_not_embedded")
	}
	if covered {
		d.warnings = append(d.warnings, warningCovered)
	}
	if tooMany {
		d.warnings = append(d.warnings, warningFields)
	}
	return d, nil
}

// drawPages draws the preview and the thumbnail of every page.
func (i *Importer) drawPages(ctx context.Context, singles [][]byte, sizes []engine.Size, into *album) ([]picturedPage, error) {
	pages := make([]picturedPage, len(singles))
	for n, single := range singles {
		p := picturedPage{pdf: single, size: sizes[n]}
		most := int(pictureSide * 72 / max(p.size.W, p.size.H)) // dpi
		var err error
		if p.preview, err = i.draw(ctx, single, min(previewDPI, most), into); err != nil {
			return nil, fmt.Errorf("draw page %d: %w", n+1, err)
		}
		thumbDPI := max(1, min(int(math.Round(thumbWidth*72/p.size.W)), most)) // a narrow page is high
		if p.thumb, err = i.draw(ctx, single, thumbDPI, into); err != nil {
			return nil, fmt.Errorf("draw page %d: %w", n+1, err)
		}
		pages[n] = p
	}
	return pages, nil
}

func (i *Importer) draw(ctx context.Context, single []byte, dpi int, into *album) (picture, error) {
	data, w, h, err := preview.JPEG(ctx, i.engine, single, 0, dpi)
	if err != nil {
		return picture{}, err
	}
	at, err := into.add(data)
	return picture{at, len(data), w, h}, err
}
