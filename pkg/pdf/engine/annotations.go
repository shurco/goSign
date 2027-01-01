package engine

import (
	"errors"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// Annot is an annotation of a file by its page and its place among those of the page, both from 0.
type Annot struct{ Page, Index int }

type annotation struct {
	index   int // among those of its page
	ref     references.FPDF_ANNOTATION
	subtype enums.FPDF_ANNOTATION_SUBTYPE
	flags   enums.FPDF_ANNOT_FLAG
}

// hidden tells if a viewer does not show the annotation. ISO 32000-1, table 165.
func (a annotation) hidden() bool {
	return a.flags&(enums.FPDF_ANNOT_FLAG_HIDDEN|enums.FPDF_ANNOT_FLAG_NOVIEW) != 0 ||
		a.flags&enums.FPDF_ANNOT_FLAG_INVISIBLE != 0 && a.subtype == enums.FPDF_ANNOT_SUBTYPE_UNKNOWN
}

func (d *Doc) eachAnnotation(page requests.Page, visit func(annotation) error) error {
	count, err := d.pdfium.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: page})
	if err != nil {
		return damaged("count the annotations", err)
	}
	for i := range count.Count {
		found, err := d.pdfium.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: page, Index: i})
		if err != nil {
			continue // the entry is no annotation, and nothing shows it
		}
		switch err := d.visitAnnotation(i, found.Annotation, visit); {
		case errors.Is(err, ErrTooManyFields): // a limit, the file is not damaged
			return err
		case err != nil:
			return damaged("read an annotation", err)
		}
	}
	return nil
}

func (d *Doc) visitAnnotation(index int, ref references.FPDF_ANNOTATION, visit func(annotation) error) error {
	subtype, err := d.pdfium.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: ref})
	if err != nil {
		return err
	}
	flags, err := d.pdfium.FPDFAnnot_GetFlags(&requests.FPDFAnnot_GetFlags{Annotation: ref})
	if err != nil {
		return err
	}
	if err := visit(annotation{index: index, ref: ref, subtype: subtype.Subtype, flags: flags.Flags}); err != nil {
		return err
	}
	_, err = d.pdfium.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: ref})
	return err
}
