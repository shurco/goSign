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
	Drawn       bool     // a text or a drop-down without a value that shows something all the same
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
		if err := r.readPage(page); err != nil {
			return nil, err
		}
	}
	return r.widgets, nil
}

type widgetReader struct {
	*form
	widgets []Widget
	count   int // of maxWidgets
	left    int // of maxWidgetText
}

// readPage reads the widgets of a page. PDFium finds the field of a widget by going through the names of the form,
// so a question about a field costs as much as the form is large: every widget gets each question once.
func (r *widgetReader) readPage(page int) error {
	return r.onLoadedPage(page, func(loaded requests.Page) error {
		// PDFium draws widgets when the form hears of the page. So their fields are read, and the limits counted,
		// before that: a file over them is refused before anything is drawn.
		ahead := map[int]Widget{} // by the place among the annotations
		err := r.eachWidget(loaded, func(a annotation) error {
			w, found, err := r.read(loaded, page, a)
			if found {
				ahead[a.index] = w
			}
			return err
		})
		if err != nil {
			return err
		}
		if err := r.keepFromDrawing(loaded); err != nil {
			return err
		}
		_, err = r.pdfium.FORM_OnAfterLoadPage(&requests.FORM_OnAfterLoadPage{Page: loaded, FormHandle: r.handle})
		if err != nil {
			return damaged("read the form", err)
		}
		defer func() {
			_, _ = r.pdfium.FORM_OnBeforeClosePage(&requests.FORM_OnBeforeClosePage{Page: loaded, FormHandle: r.handle})
		}()
		return r.eachWidget(loaded, func(a annotation) (err error) {
			w, found := ahead[a.index]
			if !found { // a widget that the form does not list has a field only now
				if w, found, err = r.read(loaded, page, a); err != nil || !found {
					return err
				}
			}
			if err := r.readLoaded(a, &w); err != nil {
				return err
			}
			r.widgets = append(r.widgets, w)
			return nil
		})
	})
}

// eachWidget visits the widgets of the page that a viewer shows.
func (r *widgetReader) eachWidget(loaded requests.Page, visit func(annotation) error) error {
	return r.eachAnnotation(loaded, func(a annotation) error {
		if a.subtype != enums.FPDF_ANNOT_SUBTYPE_WIDGET || a.hidden() {
			return nil
		}
		return visit(a)
	})
}

// text counts a string against the limit of all of them.
func (r *widgetReader) text(s string) (string, error) {
	if r.left -= len(s); r.left < 0 {
		return "", ErrTooManyFields
	}
	return s, nil
}

// read reads the field of a widget. It is false for a widget of no field and for one outside its page.
func (r *widgetReader) read(loaded requests.Page, page int, a annotation) (Widget, bool, error) {
	var none Widget
	kind, err := r.pdfium.FPDFAnnot_GetFormFieldType(&requests.FPDFAnnot_GetFormFieldType{FormHandle: r.handle, Annotation: a.ref})
	if err != nil {
		return none, false, err
	}
	w := Widget{Annot: Annot{Page: page, Index: a.index}, Type: widgetTypes[kind.FormFieldType]}
	if w.Type == 0 {
		return none, false, nil
	}
	found, err := r.pdfium.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: a.ref})
	if err != nil {
		return none, false, err
	}
	box, err := r.visibleBox(loaded, found.Rect)
	if err != nil || box.W <= 0 || box.H <= 0 {
		return none, false, err
	}
	w.Box = box
	if r.count >= maxWidgets {
		return none, false, ErrTooManyFields
	}
	r.count++
	if err := r.describe(a, &w); err != nil {
		return none, false, err
	}
	if err := r.answer(a, &w); err != nil {
		return none, false, err
	}
	return w, true, nil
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

// answer reads the value of a text or a list.
func (r *widgetReader) answer(a annotation, w *Widget) (err error) {
	switch w.Type {
	case WidgetText, WidgetCombo, WidgetList:
		if w.Value, err = r.text(r.value(a, true)); err != nil {
			return err
		}
		if w.Type != WidgetText {
			return r.choices(a, w)
		}
	}
	return nil
}

// readLoaded reads what is true only after the form has heard of the page: PDFium then tells what a button
// stands for, and has set its state and drawn its appearance if the file asks for that.
func (r *widgetReader) readLoaded(a annotation, w *Widget) (err error) {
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
	case WidgetText, WidgetCombo:
		// A list box draws its choices, which says nothing about a value.
		if w.Value == "" {
			w.Drawn, err = r.drawn(a, true)
		}
	}
	return err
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
