package engine

import (
	"errors"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

// ErrTooManyFields means that the form of a file is too large to be read field by field.
var ErrTooManyFields = errors.New("the PDF has too many fields")

// Limits of what Widgets reads. One list of choices can be shared by thousands of widgets, and each of
// them would get its own copy in memory, so the text of all of them is limited together.
const (
	maxWidgets       = 10_000
	maxWidgetOptions = 500     // of one list; a longer one is not read
	maxWidgetText    = 5 << 20 // bytes of the names, values and choices of all widgets
)

// boxGrid is the size of the picture that places are measured on: a million points to a side.
const boxGrid = 1 << 20

// WidgetType is what a widget asks for.
type WidgetType int

// Types of widgets. Push buttons and widgets that belong to no field have none.
const (
	WidgetText WidgetType = iota + 1
	WidgetCheckbox
	WidgetRadio
	WidgetCombo
	WidgetList
	WidgetSignature
)

var widgetTypes = map[enums.FPDF_FORMFIELD_TYPE]WidgetType{
	enums.FPDF_FORMFIELD_TYPE_TEXTFIELD:   WidgetText,
	enums.FPDF_FORMFIELD_TYPE_CHECKBOX:    WidgetCheckbox,
	enums.FPDF_FORMFIELD_TYPE_RADIOBUTTON: WidgetRadio,
	enums.FPDF_FORMFIELD_TYPE_COMBOBOX:    WidgetCombo,
	enums.FPDF_FORMFIELD_TYPE_LISTBOX:     WidgetList,
	enums.FPDF_FORMFIELD_TYPE_SIGNATURE:   WidgetSignature,
}

// Flags of a field. ISO 32000-1, tables 221, 228 and 230.
const (
	flagReadOnly    = 1 << 0
	flagRequired    = 1 << 1
	flagMultiSelect = 1 << 21
	flagComb        = 1 << 24
)

// Box is a place on a page in parts 0..1 of the page as it is seen, from its top left corner.
type Box struct{ X, Y, W, H float64 }

// Widget is a field of a form as it stands on a page. A field can have several of them.
type Widget struct {
	Annot
	Type        WidgetType
	Name        string // full name of the field, "a.b.c"
	Label       string // the text of the tooltip
	Box         Box
	ReadOnly    bool
	Required    bool
	Comb        bool // the text is split into MaxLen cells
	MultiSelect bool
	MaxLen      int      // of a text, 0 if the widget does not tell it
	Value       string   // of a text or a list
	Options     []string // of a list
	Selected    []int    // indexes of Options
	Export      string   // of a check box or a radio button: what it stands for
	Checked     bool
}

// Widgets returns the widgets that a viewer shows, page by page in the order of the pages. A widget that
// lies outside its page is not among them. ErrTooManyFields if the form is over the limits.
func (d *Doc) Widgets() ([]Widget, error) {
	form, err := d.openForm()
	if err != nil {
		return nil, damaged("read the form", err)
	}
	defer form.close()

	r := widgetReader{form: form, left: maxWidgetText}
	for page := range d.pages {
		err := d.eachAnnotation(page, func(a annotation) error {
			if a.subtype != enums.FPDF_ANNOT_SUBTYPE_WIDGET || a.hidden() {
				return nil
			}
			return r.read(page, a)
		})
		if r.full { // eachAnnotation calls every error a damaged file
			return nil, ErrTooManyFields
		}
		if err != nil {
			return nil, err
		}
	}
	return r.widgets, nil
}

type widgetReader struct {
	*form
	widgets []Widget
	left    int // of maxWidgetText
	full    bool
}

// text counts a string against the limit of all of them.
func (r *widgetReader) text(s string) (string, error) {
	if r.left -= len(s); r.left < 0 {
		r.full = true
		return "", ErrTooManyFields
	}
	return s, nil
}

func (r *widgetReader) read(page int, a annotation) error {
	kind, err := r.pdfium.FPDFAnnot_GetFormFieldType(&requests.FPDFAnnot_GetFormFieldType{FormHandle: r.handle, Annotation: a.ref})
	if err != nil {
		return err
	}
	w := Widget{Annot: Annot{Page: page, Index: a.index}, Type: widgetTypes[kind.FormFieldType]}
	if w.Type == 0 {
		return nil
	}
	box, err := r.box(page, a)
	if err != nil || box.W <= 0 || box.H <= 0 {
		return err
	}
	w.Box = box
	if len(r.widgets) >= maxWidgets {
		r.full = true
		return ErrTooManyFields
	}
	if err := r.describe(a, &w); err != nil {
		return err
	}
	if err := r.answer(a, &w); err != nil {
		return err
	}
	r.widgets = append(r.widgets, w)
	return nil
}

// describe reads the names and the flags of the field of the widget.
func (r *widgetReader) describe(a annotation, w *Widget) error {
	name, err := r.pdfium.FPDFAnnot_GetFormFieldName(&requests.FPDFAnnot_GetFormFieldName{FormHandle: r.handle, Annotation: a.ref})
	if err != nil {
		return err
	}
	if w.Name, err = r.text(name.FormFieldName); err != nil {
		return err
	}
	// A field without a tooltip gives an error.
	label, err := r.pdfium.FPDFAnnot_GetFormFieldAlternateName(&requests.FPDFAnnot_GetFormFieldAlternateName{FormHandle: r.handle, Annotation: a.ref})
	if err == nil {
		if w.Label, err = r.text(label.FormFieldAlternateName); err != nil {
			return err
		}
	}
	flags, err := r.pdfium.FPDFAnnot_GetFormFieldFlags(&requests.FPDFAnnot_GetFormFieldFlags{FormHandle: r.handle, Annotation: a.ref})
	if err != nil {
		return err
	}
	w.ReadOnly = flags.Flags&flagReadOnly != 0
	w.Required = flags.Flags&flagRequired != 0
	w.MultiSelect = w.Type == WidgetList && flags.Flags&flagMultiSelect != 0
	w.Comb = w.Type == WidgetText && flags.Flags&flagComb != 0
	// ponytail: PDFium reads MaxLen only from the dictionary of the widget. A field that keeps it in its
	// parent stays a text.
	if w.Type == WidgetText {
		length, err := r.pdfium.FPDFAnnot_GetNumberValue(&requests.FPDFAnnot_GetNumberValue{Annotation: a.ref, Key: "MaxLen"})
		if err == nil && length.Value >= 1 && length.Value <= maxWidgetText {
			w.MaxLen = int(length.Value)
		}
	}
	return nil
}

// answer reads what the widget holds.
func (r *widgetReader) answer(a annotation, w *Widget) error {
	switch w.Type {
	case WidgetCheckbox, WidgetRadio:
		state := r.value(a, false)
		w.Checked = state != ""
		export, err := r.pdfium.FPDFAnnot_GetFormFieldExportValue(&requests.FPDFAnnot_GetFormFieldExportValue{FormHandle: r.handle, Annotation: a.ref})
		if err == nil {
			state = export.Value
		}
		w.Export, err = r.text(state)
		return err
	case WidgetText, WidgetCombo, WidgetList:
		value, err := r.text(r.value(a, true))
		if err != nil {
			return err
		}
		w.Value = value
		if w.Type != WidgetText {
			return r.choices(a, w)
		}
	}
	return nil
}

func (r *widgetReader) choices(a annotation, w *Widget) error {
	count, err := r.pdfium.FPDFAnnot_GetOptionCount(&requests.FPDFAnnot_GetOptionCount{FormHandle: r.handle, Annotation: a.ref})
	if err != nil {
		return err
	}
	if count.OptionCount > maxWidgetOptions {
		return nil // a list that is not read offers nothing
	}
	for i := range max(count.OptionCount, 0) {
		option, err := r.pdfium.FPDFAnnot_GetOptionLabel(&requests.FPDFAnnot_GetOptionLabel{FormHandle: r.handle, Annotation: a.ref, Index: i})
		label := ""
		if err == nil { // a choice without a text gives an error
			if label, err = r.text(option.OptionLabel); err != nil {
				return err
			}
		}
		w.Options = append(w.Options, label)
		selected, err := r.pdfium.FPDFAnnot_IsOptionSelected(&requests.FPDFAnnot_IsOptionSelected{FormHandle: r.handle, Annotation: a.ref, Index: i})
		if err == nil && selected.IsOptionSelected {
			w.Selected = append(w.Selected, i)
		}
	}
	return nil
}

// box is the place of the widget on the page as it is seen: PDFium turns and crops it like the page.
func (r *widgetReader) box(page int, a annotation) (Box, error) {
	found, err := r.pdfium.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: a.ref})
	if err != nil {
		return Box{}, err
	}
	x0, y0, err := r.onGrid(page, found.Rect.Left, found.Rect.Top)
	if err != nil {
		return Box{}, err
	}
	x1, y1, err := r.onGrid(page, found.Rect.Right, found.Rect.Bottom)
	if err != nil {
		return Box{}, err
	}
	left, right := min(x0, x1), max(x0, x1)
	top, bottom := min(y0, y1), max(y0, y1)
	return Box{X: left, Y: top, W: right - left, H: bottom - top}, nil
}

// onGrid is a point of the page in parts of the page as it is seen, cut off at its edges.
func (r *widgetReader) onGrid(page int, x, y float32) (float64, float64, error) {
	point, err := r.pdfium.FPDF_PageToDevice(&requests.FPDF_PageToDevice{
		Page: r.Doc.page(page), SizeX: boxGrid, SizeY: boxGrid, PageX: float64(x), PageY: float64(y),
	})
	if err != nil {
		return 0, 0, err
	}
	part := func(device int) float64 { return min(max(float64(device)/boxGrid, 0), 1) }
	return part(point.DeviceX), part(point.DeviceY), nil
}
