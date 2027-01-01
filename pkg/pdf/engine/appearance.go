package engine

import (
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// When a form hears of a page, PDFium draws every widget of it that has no appearance, a list box with all of
// its choices. A small file with many widgets that share one long list takes minutes there.
//
// ponytail: in a file with NeedAppearances PDFium draws every widget, whatever it has. Only the limits that
// are counted before bound that, and not for widgets that Widgets does not read, such as hidden ones. Timeout
// does.

// keepFromDrawing gives every widget of the page an appearance, so that PDFium draws none. The change is only
// in memory: nothing saves a file whose widgets are read.
func (f *form) keepFromDrawing(page requests.Page) error {
	return f.eachAnnotation(page, func(a annotation) error {
		if a.subtype != enums.FPDF_ANNOT_SUBTYPE_WIDGET {
			return nil // a hidden widget is drawn too
		}
		if f.setRollover(a) == nil {
			return nil
		}
		// PDFium gives no appearance to a widget of no size: it gets one for that moment.
		rect, err := f.pdfium.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: a.ref})
		if err != nil {
			return err
		}
		if err := f.setRect(a, structs.FPDF_FS_RECTF{Right: 1, Top: 1}); err != nil {
			return err
		}
		if err := f.setRollover(a); err != nil {
			return err
		}
		return f.setRect(a, rect.Rect)
	})
}

// setRollover sets an empty rollover appearance. PDFium only asks whether there is a dictionary of appearances,
// and the normal one, which tells what a button stands for, stays as it is.
func (f *form) setRollover(a annotation) error {
	var nothing string
	_, err := f.pdfium.FPDFAnnot_SetAP(&requests.FPDFAnnot_SetAP{
		Annotation: a.ref, AppearanceMode: enums.FPDF_ANNOT_APPEARANCEMODE_ROLLOVER, Value: &nothing,
	})
	return err
}

func (f *form) setRect(a annotation, rect structs.FPDF_FS_RECTF) error {
	_, err := f.pdfium.FPDFAnnot_SetRect(&requests.FPDFAnnot_SetRect{Annotation: a.ref, Rect: rect})
	return err
}
