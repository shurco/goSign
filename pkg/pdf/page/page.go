// Package page works with the pages of PDF files: it reads what a file has, cleans it, cuts it, joins and overlays it.
package page

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/shurco/firmisto/pkg/pdf/engine"
)

// maxSizeDifference is how many points the sizes of a page and of its layer may differ.
const maxSizeDifference = 1

// Info is what a file has. The facts of an encrypted file are not known.
type Info struct {
	Pages     []engine.Size
	Encrypted bool
	engine.Facts
}

// Inspect reads the file without changing it. An encrypted file is not an error here, every other refusal is.
// kept are the widgets whose value is taken over, see engine.Doc.Facts.
func Inspect(ctx context.Context, e *engine.Engine, data []byte, kept ...engine.Annot) (Info, error) {
	var info Info
	err := e.Do(ctx, data, func(d *engine.Doc) (err error) {
		for page := range d.Pages() {
			size, err := d.Size(page)
			if err != nil {
				return err
			}
			info.Pages = append(info.Pages, size)
		}
		info.Facts, err = d.Facts(kept...)
		return err
	})
	if errors.Is(err, engine.ErrEncrypted) {
		return Info{Encrypted: true}, nil
	}
	if err != nil {
		return Info{}, err
	}
	return info, nil
}

// Normalize draws the pages into a new file: fields and annotations become content, a rotation becomes part of the
// content too. Actions, links, attachments and the title and author of the file stay behind. So do the
// annotations in without: nothing of them is drawn.
func Normalize(ctx context.Context, e *engine.Engine, data []byte, without ...engine.Annot) ([]byte, error) {
	file, _, err := NormalizeErasing(ctx, e, data, nil, without...)
	return file, err
}

// Finder reads the text of a page, which engine.Doc.Text gives, and returns what of it is to be taken out.
type Finder func(page int, chars []engine.Char, skipped bool) []engine.Span

// NormalizeErasing is Normalize that takes out of the text what find returns. covered tells that some of it
// could not be removed: a white rectangle hides it, and it can still be read from the file.
func NormalizeErasing(ctx context.Context, e *engine.Engine, data []byte, find Finder, without ...engine.Annot) (file []byte, covered bool, err error) {
	file, err = build(ctx, e, data, func(d, out *engine.Doc) error {
		for _, a := range without {
			if err := d.Hide(a.Page, a.Index); err != nil {
				return err
			}
		}
		flat, err := d.Flatten()
		if err != nil {
			return err
		}
		if find == nil {
			return addPages(out, flat)
		}
		for page := range flat.Pages() {
			hidden, err := erase(out, flat, page, find)
			if err != nil {
				return err
			}
			covered = covered || hidden
		}
		return nil
	})
	return file, covered, err
}

// erase adds the page to out without what find returns for it.
func erase(out, from *engine.Doc, page int, find Finder) (covered bool, err error) {
	chars, skipped, err := from.Text(page)
	if err != nil {
		return false, err
	}
	spans := find(page, chars, skipped)
	if len(spans) == 0 {
		return false, out.AddPage(from, page)
	}
	clean, covers, err := from.Erase(page, spans)
	if err != nil {
		return false, err
	}
	covered = len(covers) > 0
	if clean == nil {
		return covered, out.AddCovered(from, page, covers)
	}
	if err := out.AddCovered(clean, 0, covers); err != nil {
		return false, err
	}
	return covered, clean.Close()
}

// Split gives one file for each page, in the order of the pages.
func Split(ctx context.Context, e *engine.Engine, data []byte) ([][]byte, error) {
	var files [][]byte
	err := e.Do(ctx, data, func(d *engine.Doc) error {
		for page := range d.Pages() {
			file, err := single(d, page)
			if err != nil {
				return err
			}
			files = append(files, file)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func single(d *engine.Doc, page int) ([]byte, error) {
	out, err := d.New()
	if err != nil {
		return nil, err
	}
	if err := out.AddPage(d, page); err != nil {
		return nil, err
	}
	file, err := out.Save()
	if err != nil {
		return nil, err
	}
	return file, out.Close()
}

// Append puts the pages of all files behind each other.
func Append(ctx context.Context, e *engine.Engine, docs ...[]byte) ([]byte, error) {
	if len(docs) == 0 {
		return nil, errors.New("no file to append")
	}
	return build(ctx, e, docs[0], func(first, out *engine.Doc) error {
		if err := addPages(out, first); err != nil {
			return err
		}
		for _, data := range docs[1:] {
			next, err := out.Open(data)
			if err != nil {
				return err
			}
			if err := addPages(out, next); err != nil {
				return err
			}
			if err := next.Close(); err != nil {
				return err
			}
		}
		return nil
	})
}

// Stamp draws each page of layer over the same page of base.
func Stamp(ctx context.Context, e *engine.Engine, base, layer []byte) ([]byte, error) {
	return build(ctx, e, base, func(d, out *engine.Doc) error {
		over, err := out.Open(layer)
		if err != nil {
			return err
		}
		if over.Pages() != d.Pages() {
			return fmt.Errorf("the layer has %d pages, the file has %d", over.Pages(), d.Pages())
		}
		for page := range d.Pages() {
			if err := sameSize(d, over, page); err != nil {
				return err
			}
			if err := out.AddPage(d, page, over); err != nil {
				return err
			}
		}
		return nil
	})
}

func sameSize(a, b *engine.Doc, page int) error {
	want, err := a.Size(page)
	if err != nil {
		return err
	}
	got, err := b.Size(page)
	if err != nil {
		return err
	}
	if math.Abs(want.W-got.W) > maxSizeDifference || math.Abs(want.H-got.H) > maxSizeDifference {
		return fmt.Errorf("page %d of the layer is %g x %g points, the page is %g x %g", page+1, got.W, got.H, want.W, want.H)
	}
	return nil
}

// build opens data and returns the new file that fill puts together.
func build(ctx context.Context, e *engine.Engine, data []byte, fill func(d, out *engine.Doc) error) ([]byte, error) {
	var file []byte
	err := e.Do(ctx, data, func(d *engine.Doc) error {
		out, err := d.New()
		if err != nil {
			return err
		}
		if err := fill(d, out); err != nil {
			return err
		}
		file, err = out.Save()
		return err
	})
	if err != nil {
		return nil, err
	}
	return file, nil
}

func addPages(out, from *engine.Doc) error {
	for page := range from.Pages() {
		if err := out.AddPage(from, page); err != nil {
			return err
		}
	}
	return nil
}
