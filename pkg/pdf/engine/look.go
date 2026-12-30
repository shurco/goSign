package engine

import (
	"crypto/sha256"
	"errors"
	"image"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

// Look is what a page looks like. Two pages are equal if a person sees no difference.
type Look struct {
	size   Size
	pixels [sha256.Size]byte
}

// Look draws a page with its annotations and the fields of its form. Like JPEG, it lowers dpi for a large page.
func (d *Doc) Look(page, dpi int) (Look, error) {
	size, err := d.Size(page)
	if err != nil {
		return Look{}, err
	}
	dpi, err = d.fittingDPI(page, dpi)
	if err != nil {
		return Look{}, err
	}
	drawn, err := d.pdfium.RenderPageInDPI(&requests.RenderPageInDPI{
		Page:        d.page(page),
		DPI:         dpi,
		RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT,
		RenderForm:  true, // PDFium counts the fields not as annotations
	})
	if err != nil {
		return Look{}, damaged("draw a page", err)
	}
	defer drawn.Cleanup()
	picture, ok := drawn.Result.RenderedImage.(*image.RGBA)
	if !ok {
		return Look{}, damaged("draw a page", errors.New("there is no picture"))
	}
	return Look{size: size, pixels: sha256.Sum256(picture.Pix)}, nil
}

// Hide lets a viewer show the page without this annotation, by its place in the page. The file in memory changes, not data.
func (d *Doc) Hide(page, annotation int) error {
	found, err := d.pdfium.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: d.page(page), Index: annotation})
	if err != nil {
		return damaged("read an annotation", err)
	}
	_, err = d.pdfium.FPDFAnnot_SetFlags(&requests.FPDFAnnot_SetFlags{Annotation: found.Annotation, Flags: enums.FPDF_ANNOT_FLAG_HIDDEN})
	if err == nil {
		_, err = d.pdfium.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: found.Annotation})
	}
	if err != nil {
		return damaged("hide an annotation", err)
	}
	return nil
}
