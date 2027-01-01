package engine

import (
	"cmp"
	"slices"
	"strings"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// form reads the fields of a file.
type form struct {
	*Doc
	handle references.FPDF_FORMHANDLE
}

func (d *Doc) openForm() (*form, error) {
	opened, err := d.pdfium.FPDFDOC_InitFormFillEnvironment(&requests.FPDFDOC_InitFormFillEnvironment{
		Document: d.ref,
		FormFillInfo: structs.FPDF_FORMFILLINFO{ // go-pdfium wants all of them, reading calls none
			FFI_Invalidate:         func(references.FPDF_PAGE, float64, float64, float64, float64) {},
			FFI_SetCursor:          func(enums.FXCT) {},
			FFI_SetTimer:           func(int, func(int)) int { return 0 },
			FFI_KillTimer:          func(int) {},
			FFI_GetLocalTime:       func() structs.FPDF_SYSTEMTIME { return structs.FPDF_SYSTEMTIME{} },
			FFI_GetPage:            func(references.FPDF_DOCUMENT, int) *references.FPDF_PAGE { return nil },
			FFI_GetRotation:        func(references.FPDF_PAGE) enums.FPDF_PAGE_ROTATION { return enums.FPDF_PAGE_ROTATION_NONE },
			FFI_ExecuteNamedAction: func(string) {},
		},
	})
	if err != nil {
		return nil, err
	}
	return &form{Doc: d, handle: opened.FormHandle}, nil
}

func (f *form) close() {
	_, _ = f.pdfium.FPDFDOC_ExitFormFillEnvironment(&requests.FPDFDOC_ExitFormFillEnvironment{FormHandle: f.handle})
}

// typedFields have text as their value. A frame or a background alone does not show it.
var typedFields = []enums.FPDF_FORMFIELD_TYPE{
	enums.FPDF_FORMFIELD_TYPE_TEXTFIELD, enums.FPDF_FORMFIELD_TYPE_COMBOBOX, enums.FPDF_FORMFIELD_TYPE_LISTBOX,
}

// lostValue is the name of the field if the widget has a value that the page does not show. Viewers draw such a
// value themselves, flattening loses it without an error. A value of a field that somebody takes over (taken) is
// not lost. A value of the widget alone is: PDFium makes one field of all widgets of a name and tells only the
// value of the first.
func (f *form) lostValue(a annotation, taken bool) (string, error) {
	if a.hidden() {
		return "", nil
	}
	kind, err := f.pdfium.FPDFAnnot_GetFormFieldType(&requests.FPDFAnnot_GetFormFieldType{FormHandle: f.handle, Annotation: a.ref})
	if err != nil {
		return "", err
	}
	typed := slices.Contains(typedFields, kind.FormFieldType)

	value, own := f.value(a, typed), ""
	if typed {
		own = f.entry(a, "V")
	}
	alone := strings.TrimSpace(own) != "" && own != value
	if !alone && (taken || strings.TrimSpace(value) == "") {
		return "", nil
	}
	drawn, err := f.drawn(a, typed)
	if err != nil || drawn {
		return "", err
	}
	name, err := f.pdfium.FPDFAnnot_GetFormFieldName(&requests.FPDFAnnot_GetFormFieldName{FormHandle: f.handle, Annotation: a.ref})
	if err == nil && name.FormFieldName != "" {
		return name.FormFieldName, nil
	}
	return cmp.Or(f.entry(a, "T"), "?"), nil // the page has the widget, the form does not list it
}

// value of a check box is the state of this widget: the value that PDFium gives is wrong without an appearance.
func (f *form) value(a annotation, typed bool) string {
	if typed {
		value, err := f.pdfium.FPDFAnnot_GetFormFieldValue(&requests.FPDFAnnot_GetFormFieldValue{FormHandle: f.handle, Annotation: a.ref})
		if err == nil {
			return value.FormFieldValue
		}
	}
	state := cmp.Or(f.entry(a, "AS"), f.entry(a, "V"))
	if state == "Off" {
		return ""
	}
	return state
}

// entry is a string or a name in the dictionary of the annotation, empty if there is none.
func (f *form) entry(a annotation, key string) string {
	value, err := f.pdfium.FPDFAnnot_GetStringValue(&requests.FPDFAnnot_GetStringValue{Annotation: a.ref, Key: key})
	if err != nil {
		return ""
	}
	return value.Value
}

func (f *form) drawn(a annotation, typed bool) (bool, error) {
	count, err := f.pdfium.FPDFAnnot_GetObjectCount(&requests.FPDFAnnot_GetObjectCount{Annotation: a.ref})
	if err != nil {
		return false, err
	}
	if !typed {
		return count.Count > 0, nil
	}
	for i := range count.Count {
		if !f.spend(1) {
			return false, ErrTooManyFields
		}
		object, err := f.pdfium.FPDFAnnot_GetObject(&requests.FPDFAnnot_GetObject{Annotation: a.ref, Index: i})
		if err != nil {
			return false, err
		}
		kind, err := f.pdfium.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: object.PageObject})
		if err != nil {
			return false, err
		}
		if kind.Type != enums.FPDF_PAGEOBJ_PATH {
			return true, nil
		}
	}
	return false, nil
}
