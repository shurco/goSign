// Package overlay draws the answers of the signers on the pages of a document.
package overlay

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/signintech/gopdf"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/picture"
)

// Input is a document with its answers.
type Input struct {
	Form   docform.Form
	Pages  map[string][]byte // a PDF with one page by the id of the page
	Values map[string]any    // the answers of all signers by the id of the field
}

// Render returns one PDF with all pages of the form in their order and the answers on them. missing has the characters
// that the font does not have, each once: they are drawn as frames.
//
// An answer without room is ErrNoRoom and is never cut: Fit finds it before somebody signs.
func Render(ctx context.Context, e *engine.Engine, in Input) (pdf []byte, missing string, err error) {
	files := make([][]byte, len(in.Form.Pages))
	for i, p := range in.Form.Pages {
		file, found := in.Pages[p.ID]
		if !found {
			return nil, "", fmt.Errorf("overlay: page %q has no file", p.ID)
		}
		files[i] = file
	}
	base, err := page.Append(ctx, e, files...)
	if err != nil {
		return nil, "", fmt.Errorf("overlay: join the pages: %w", err)
	}
	sizes, err := readSizes(ctx, e, base)
	if err != nil {
		return nil, "", fmt.Errorf("overlay: read the pages: %w", err)
	}
	if len(sizes) != len(files) {
		return nil, "", errors.New("overlay: a file has more than one page")
	}

	var unknown []rune
	note := func(r rune) {
		if !slices.Contains(unknown, r) {
			unknown = append(unknown, r)
		}
	}
	// Every page has a file of its own: all pages of one file share their pictures and fonts, and PDFium copies what
	// they share into every page that it writes.
	layers, pictures := make([][]byte, len(files)), picture.Cache{}
	for i, p := range in.Form.Pages {
		if err := ctx.Err(); err != nil { // hundreds of pages with pictures take their time
			return nil, "", err
		}
		if layers[i], err = drawLayer(in, p.ID, sizes[i], note, pictures); err != nil {
			return nil, "", fmt.Errorf("overlay: %w", err)
		}
	}
	layer, err := page.Append(ctx, e, layers...)
	if err != nil {
		return nil, "", fmt.Errorf("overlay: join the layers: %w", err)
	}
	if pdf, err = page.Stamp(ctx, e, base, layer); err != nil {
		return nil, "", fmt.Errorf("overlay: draw over the pages: %w", err)
	}
	return pdf, string(unknown), nil
}

func readSizes(ctx context.Context, e *engine.Engine, pdf []byte) ([]engine.Size, error) {
	var sizes []engine.Size
	err := e.Do(ctx, pdf, func(d *engine.Doc) error {
		for i := range d.Pages() {
			size, err := d.Size(i)
			if err != nil {
				return err
			}
			sizes = append(sizes, size)
		}
		return nil
	})
	return sizes, err
}

// drawLayer returns a transparent page with the answers that stand on this page of the form.
func drawLayer(in Input, pageID string, size engine.Size, missing func(rune), pictures picture.Cache) ([]byte, error) {
	p := newPen(size, missing)
	p.pictures = pictures
	p.AddPage()
	for _, field := range in.Form.Fields {
		number, _ := in.Values[field.ID+docform.SignatureIDSuffix].(string)
		for _, place := range field.Places {
			if place.PageID != pageID {
				continue
			}
			if err := p.draw(field, place, in.Values[field.ID], number, rectOf(place, size)); err != nil {
				return nil, fmt.Errorf("field %q on page %q: %w", field.ID, pageID, err)
			}
		}
	}
	return p.GetBytesPdfReturnErr()
}

// Fit gives a text for every field whose answer has no room in one of its places, by the id of the field. Sizes are
// those of the pages by their id.
func Fit(form docform.Form, sizes map[string]engine.Size, values map[string]any) map[string]string {
	p := newPen(engine.Size{}, nil)
	faults := map[string]string{}
	for _, field := range form.Fields {
		for _, place := range field.Places {
			// A place on a page that the form does not have is not drawn.
			isDrawn := slices.ContainsFunc(form.Pages, func(page docform.Page) bool { return page.ID == place.PageID })
			if isDrawn && p.hasRoom(field, place, values[field.ID], rectOf(place, sizes[place.PageID])) != nil {
				faults[field.ID] = "The answer is too long for its place in the document. Shorten it"
			}
		}
	}
	return faults
}

// pen writes into one file.
type pen struct {
	*gopdf.GoPdf
	missing  func(rune)    // gets the characters that the font does not have
	pictures picture.Cache // of the whole document
}

func newPen(size engine.Size, missing func(rune)) pen {
	pdf := new(gopdf.GoPdf)
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: size.W, H: size.H}})
	return pen{GoPdf: pdf, missing: missing}
}
