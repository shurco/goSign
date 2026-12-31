package engine

import (
	"errors"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
)

// Close frees a file that Open, New or Flatten made. Without it the file stays in memory until Do returns.
func (d *Doc) Close() error {
	if _, err := d.pdfium.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.ref}); err != nil {
		return damaged("close", err)
	}
	return nil
}

// Flatten copies the pages into a new file and makes the annotations and the fields that a person sees part of
// their content. It works on a copy because PDFium drops the fonts that a page inherits from the page tree when
// it flattens the page itself. The copy gives every page its own.
func (d *Doc) Flatten() (*Doc, error) {
	flat, err := d.New()
	if err != nil {
		return nil, err
	}
	if err := flat.importPages(d); err != nil {
		return nil, err
	}
	for page := range flat.pages {
		if err := flat.keepBox(d, page); err != nil {
			return nil, err
		}
		if err := flat.flattenPage(page); err != nil {
			return nil, err
		}
	}
	return flat, nil
}

// keepBox gives a copied page the visible part of the original, which check has compared with the limit. PDFium would
// lose it: it copies a page without a MediaBox with the CropBox as the MediaBox. To flatten a page, it makes the
// CropBox the MediaBox and cuts off the annotations outside of it, and for an empty CropBox it takes letter size.
// So both boxes are set before that. A CropBox can have any size, a viewer shows only what is inside the MediaBox.
func (d *Doc) keepBox(from *Doc, page int) error {
	if _, err := from.visibleSize(page); err != nil {
		return err
	}
	seen, err := d.pdfium.FPDF_GetPageBoundingBox(&requests.FPDF_GetPageBoundingBox{Page: from.page(page)})
	if err != nil {
		return damaged("read the box of a page", err)
	}
	box := seen.Rect
	_, err = d.pdfium.FPDFPage_SetMediaBox(&requests.FPDFPage_SetMediaBox{
		Page: d.page(page), Left: box.Left, Bottom: box.Bottom, Right: box.Right, Top: box.Top,
	})
	if err == nil {
		_, err = d.pdfium.FPDFPage_SetCropBox(&requests.FPDFPage_SetCropBox{
			Page: d.page(page), Left: box.Left, Bottom: box.Bottom, Right: box.Right, Top: box.Top,
		})
	}
	if err != nil {
		return damaged("set the box of a page", err)
	}
	return nil
}

// visibleSize is the size of a page for a new file. A page of which nothing is visible is refused: PDFium would write
// a blank page of letter size in its place. To open such a file is no error, so that its signatures can be checked.
func (d *Doc) visibleSize(page int) (Size, error) {
	size, err := d.Size(page)
	if err == nil && min(size.W, size.H) <= 0 {
		err = damaged("read the size of a page", errors.New("nothing of the page is visible"))
	}
	return size, err
}

func (d *Doc) flattenPage(page int) error {
	if err := d.eachAnnotation(page, d.showOrHide); err != nil {
		return err
	}
	done, err := d.pdfium.FPDFPage_Flatten(&requests.FPDFPage_Flatten{
		Page:  d.page(page),
		Usage: requests.FPDFPage_FlattenUsageNormalDisplay,
	})
	if err == nil && done.Result == responses.FPDFPage_FlattenResultFail {
		err = errors.New("no reason given")
	}
	if err != nil {
		return damaged("flatten a page", err)
	}
	return nil
}

// showOrHide sets the flags so that PDFium flattens what a viewer shows: by itself it keeps an annotation with
// NoView and drops every one with Invisible, which is only for types that the viewer does not know.
func (d *Doc) showOrHide(a annotation) error {
	flags := enums.FPDF_ANNOT_FLAG_NONE
	if a.hidden() {
		flags = enums.FPDF_ANNOT_FLAG_HIDDEN
	}
	_, err := d.pdfium.FPDFAnnot_SetFlags(&requests.FPDFAnnot_SetFlags{Annotation: a.ref, Flags: flags})
	return err
}

// AddPage adds a page of the same size and draws a page of another file on it, then the same page of the files over
// it. PDFium turns and moves the content, so the new page has no rotation and starts at 0, 0. Nothing else of the
// old page comes along: no actions, links or fields.
//
// The page is made in a file of its own and copied from there: to write the content of a page, PDFium goes
// through all objects of the file, and with 500 pages that takes most of a minute.
func (d *Doc) AddPage(from *Doc, page int, over ...*Doc) error {
	size, err := from.visibleSize(page)
	if err != nil {
		return err
	}
	sheet, err := d.New()
	if err != nil {
		return err
	}
	created, err := d.pdfium.FPDFPage_New(&requests.FPDFPage_New{Document: sheet.ref, Width: size.W, Height: size.H})
	if err != nil {
		return damaged("add a page", err)
	}
	sheet.pages = 1
	target := requests.Page{ByReference: &created.Page}
	for _, layer := range append([]*Doc{from}, over...) {
		if err := sheet.draw(target, layer, page); err != nil {
			return damaged("draw on a page", err)
		}
	}
	if _, err := d.pdfium.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: target}); err != nil {
		return damaged("add a page", err)
	}
	if err := d.importPages(sheet); err != nil {
		return err
	}
	return sheet.Close()
}

// draw puts a page of another file on a page as one object.
func (d *Doc) draw(target requests.Page, from *Doc, page int) error {
	content, err := d.pdfium.FPDF_NewXObjectFromPage(&requests.FPDF_NewXObjectFromPage{
		Source: from.ref, Destination: d.ref, SourcePageIndex: page,
	})
	if err != nil {
		return err
	}
	object, err := d.pdfium.FPDF_NewFormObjectFromXObject(&requests.FPDF_NewFormObjectFromXObject{XObject: content.XObject})
	if err != nil {
		return err
	}
	if _, err := d.pdfium.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: target, PageObject: object.PageObject}); err != nil {
		return err
	}
	_, err = d.pdfium.FPDF_CloseXObject(&requests.FPDF_CloseXObject{XObject: content.XObject})
	return err
}

// importPages copies all pages with everything on them behind the pages of d.
func (d *Doc) importPages(from *Doc) error {
	_, err := d.pdfium.FPDF_ImportPagesByIndex(&requests.FPDF_ImportPagesByIndex{Source: from.ref, Destination: d.ref, Index: d.pages})
	if err != nil {
		return damaged("copy the pages", err)
	}
	d.pages += from.pages
	return nil
}
