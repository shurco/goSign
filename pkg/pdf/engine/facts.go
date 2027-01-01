package engine

import (
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

// Facts is what a person has to know before the file becomes a template.
type Facts struct {
	Signed, XFA, HasForm, HasLinks bool

	HiddenLayers bool // a layer is off: PDFium would show it in the new file

	LostValue  string // name of the first field that has a value and no appearance, empty if there is none
	LooseFonts bool   // text in a font that is not in the file and not one of the 14 standard ones
}

// maxObjects is how many objects of the pages Facts looks at: go-pdfium keeps a handle for each until Do returns.
// ponytail: in a file with more, a loose font on the last pages goes unnoticed. It is only a warning.
const maxObjects = 100_000

// Facts reads the file without changing it. The values of the widgets in kept are taken over by somebody, so
// LostValue is not about them, unless a widget has another value than its field.
func (d *Doc) Facts(kept ...Annot) (Facts, error) {
	var facts Facts
	var err error
	if facts.Signed, err = d.signed(); err != nil {
		return Facts{}, damaged("read the signatures", err)
	}
	form, err := d.pdfium.FPDF_GetFormType(&requests.FPDF_GetFormType{Document: d.ref})
	if err != nil {
		return Facts{}, damaged("read the form", err)
	}
	facts.XFA = form.FormType == enums.FPDF_FORMTYPE_XFA_FULL || form.FormType == enums.FPDF_FORMTYPE_XFA_FOREGROUND

	if err := d.annotationFacts(&facts, kept); err != nil {
		return Facts{}, err
	}

	if facts.HiddenLayers, err = d.hiddenLayers(); err != nil {
		return Facts{}, damaged("read the layers", err)
	}

	flat, err := d.Flatten() // the text of the fields counts too
	if err != nil {
		return Facts{}, err
	}
	if facts.LooseFonts, err = flat.looseFonts(); err != nil {
		return Facts{}, damaged("read the fonts", err)
	}
	return facts, flat.Close()
}

// signed tells if there is a signature. A field that waits for one does not count.
func (d *Doc) signed() (bool, error) {
	count, err := d.pdfium.FPDF_GetSignatureCount(&requests.FPDF_GetSignatureCount{Document: d.ref})
	if err != nil {
		return false, err
	}
	for i := range count.Count {
		field, err := d.pdfium.FPDF_GetSignatureObject(&requests.FPDF_GetSignatureObject{Document: d.ref, Index: i})
		if err != nil {
			return false, err
		}
		signature, err := d.pdfium.FPDFSignatureObj_GetContents(&requests.FPDFSignatureObj_GetContents{Signature: field.Signature})
		if err != nil {
			return false, err
		}
		if len(signature.Contents) > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (d *Doc) annotationFacts(facts *Facts, kept []Annot) error {
	form, err := d.openForm()
	if err != nil {
		return damaged("read the form", err)
	}
	defer form.close()

	taken := make(map[Annot]bool, len(kept))
	for _, a := range kept {
		taken[a] = true
	}
	for page := range d.pages {
		err := d.eachAnnotation(d.page(page), func(a annotation) (err error) {
			switch a.subtype {
			case enums.FPDF_ANNOT_SUBTYPE_LINK:
				facts.HasLinks = true
			case enums.FPDF_ANNOT_SUBTYPE_WIDGET:
				facts.HasForm = true
				if facts.LostValue == "" {
					facts.LostValue, err = form.lostValue(a, taken[Annot{Page: page, Index: a.index}])
				}
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}
