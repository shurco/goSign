package pdfimport

import (
	"context"
	"fmt"
	"math"

	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/pdf/page"
	"github.com/shurco/gosign/pkg/pdf/preview"
	"github.com/shurco/gosign/pkg/pdf/verify"
)

const (
	previewDPI  = 150
	thumbWidth  = 200  // pixels, about
	pictureSide = 2500 // pixels of the longest side of a picture at most: a large page gets a lower dpi
	// The pictures of a file wait in memory for the transaction. This is 500 KB for each of 500 pages:
	// enough for text and scans, but noise can take megabytes a page.
	maxPicturesSize = 256 << 20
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
func (i *Importer) read(ctx context.Context, file Upload) (document, error) {
	data, err := file()
	if err != nil {
		return document{}, err
	}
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
	// Damaged pictures and texts stay as they are. The check of the finished file refuses some of them, and
	// then the document gets no PDF after everybody has signed. So they are refused here.
	if err := verify.Sound(ctx, normalized); err != nil {
		return document{}, err
	}
	singles, err := page.Split(ctx, i.engine, normalized)
	if err != nil {
		return document{}, err
	}

	d := document{source: data}
	for _, single := range singles {
		d.size += int64(len(single))
	}
	if d.size > files.MaxPagesSize {
		return document{}, errTooLarge
	}
	if d.pages, err = i.drawPages(ctx, singles, info.Pages); err != nil {
		return document{}, err
	}

	if info.HasLinks {
		d.warnings = append(d.warnings, "links_removed")
	}
	if info.LooseFonts {
		d.warnings = append(d.warnings, "fonts_not_embedded")
	}
	return d, nil
}

// drawPages draws the preview and the thumbnail of every page.
func (i *Importer) drawPages(ctx context.Context, singles [][]byte, sizes []engine.Size) ([]picturedPage, error) {
	pages := make([]picturedPage, len(singles))
	total := 0
	for n, single := range singles {
		p := picturedPage{pdf: single, size: sizes[n]}
		most := int(pictureSide * 72 / max(p.size.W, p.size.H)) // dpi
		var err error
		if p.preview, err = i.draw(ctx, single, min(previewDPI, most)); err != nil {
			return nil, fmt.Errorf("draw page %d: %w", n+1, err)
		}
		thumbDPI := max(1, min(int(math.Round(thumbWidth*72/p.size.W)), most)) // a narrow page is high
		if p.thumb, err = i.draw(ctx, single, thumbDPI); err != nil {
			return nil, fmt.Errorf("draw page %d: %w", n+1, err)
		}
		if total += len(p.preview.data) + len(p.thumb.data); total > i.picturesLimit {
			return nil, errTooLarge
		}
		pages[n] = p
	}
	return pages, nil
}

func (i *Importer) draw(ctx context.Context, single []byte, dpi int) (picture, error) {
	data, w, h, err := preview.JPEG(ctx, i.engine, single, 0, dpi)
	return picture{data, w, h}, err
}
