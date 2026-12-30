package pdfimport

import (
	"context"
	"fmt"
	"math"

	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/pdf/page"
	"github.com/shurco/gosign/pkg/pdf/preview"
)

const (
	previewDPI = 150
	thumbWidth = 200 // pixels, about
)

// document is an uploaded file that passed the checks.
type document struct {
	source   []byte
	pages    []picturedPage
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
	data []byte
	w, h int // pixels
}

// read does all the work of PDFium. It needs no database, so no transaction waits for it.
func (i *Importer) read(ctx context.Context, data []byte) (document, error) {
	d, err := i.split(ctx, data)
	if err != nil {
		return document{}, refused(err)
	}
	return d, nil
}

func (i *Importer) split(ctx context.Context, data []byte) (document, error) {
	info, err := page.Inspect(ctx, i.engine, data)
	if err != nil {
		return document{}, err
	}
	if err := check(info); err != nil {
		return document{}, err
	}

	// The source is stored as it is: what a later version reads from its forms and texts, it can read then.
	normalized, err := page.Normalize(ctx, i.engine, data)
	if err != nil {
		return document{}, err
	}
	singles, err := page.Split(ctx, i.engine, normalized)
	if err != nil {
		return document{}, err
	}

	d := document{source: data, pages: make([]picturedPage, len(singles))}
	for _, single := range singles {
		d.size += int64(len(single))
	}
	if d.size > files.MaxPagesSize {
		return document{}, errTooLarge
	}
	for n, single := range singles {
		p := picturedPage{pdf: single, size: info.Pages[n]}
		if p.preview, err = i.draw(ctx, single, previewDPI); err != nil {
			return document{}, fmt.Errorf("draw page %d: %w", n+1, err)
		}
		thumbDPI := max(1, int(math.Round(thumbWidth*72/p.size.W)))
		if p.thumb, err = i.draw(ctx, single, thumbDPI); err != nil {
			return document{}, fmt.Errorf("draw page %d: %w", n+1, err)
		}
		d.pages[n] = p
	}

	if info.HasLinks {
		d.warnings = append(d.warnings, "links_removed")
	}
	if info.LooseFonts {
		d.warnings = append(d.warnings, "fonts_not_embedded")
	}
	return d, nil
}

func (i *Importer) draw(ctx context.Context, single []byte, dpi int) (picture, error) {
	data, w, h, err := preview.JPEG(ctx, i.engine, single, 0, dpi)
	return picture{data, w, h}, err
}
