package pdfimport

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"
	"uuid"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/form"
	"github.com/shurco/firmisto/pkg/pdf/page"
)

// warningFields means that the file has a form whose fields did not become fields of the template: its
// pages show them as they were.
const warningFields = "fields_not_imported"

// maxValue is how many characters a value of a form may have to become the value of a field.
const maxValue = 10_000

// formFields reads the fields of the file that become fields of a template, as many as c takes. A field
// that is not among them stays a part of its page: a read-only one, which nobody could fill, one that the file
// answers if c takes blank ones only, and one whose value, places or look a field of a template cannot hold.
// skipped tells that a field is left on its page for its look, or that the fields, their places or their choices
// were too many: then none of them is taken.
func (i *Importer) formFields(ctx context.Context, data []byte, c *collector) (fields []form.Field, skipped bool, err error) {
	fields, skipped, err = form.Fields(ctx, i.engine, data)
	if errors.Is(err, engine.ErrTooManyFields) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	fields = slices.DeleteFunc(fields, func(f form.Field) bool {
		value, _ := f.Value.(string)
		answered := f.Value != nil && f.Value != false // a box that is not ticked is no answer
		return f.ReadOnly || c.options.BlankOnly && answered ||
			utf8.RuneCountInString(value) > maxValue || len(f.Places) > docform.MaxPages
	})
	places, choices := 0, 0
	for _, f := range fields {
		places, choices = places+len(f.Places), choices+len(f.Options)
	}
	if len(fields) > c.left() || !c.takes(places, choices) {
		return nil, true, nil
	}
	return fields, skipped, nil
}

// checkValues refuses the file if it has a value that neither a page shows nor one of the fields takes over.
// Writer leaves the drawing of values to the viewer: its appearances are empty.
func (i *Importer) checkValues(ctx context.Context, data []byte, info page.Info, fields []form.Field) error {
	lost := info.LostValue
	var kept []engine.Annot
	for _, f := range fields {
		if f.Value != nil {
			kept = append(kept, widgetsOf([]form.Field{f})...)
		}
	}
	if lost != "" && len(kept) > 0 {
		// The file is read again: the first look has told that a value is lost, not that no field keeps it.
		again, err := page.Inspect(ctx, i.engine, data, kept...)
		if err != nil {
			return err
		}
		lost = again.LostValue
	}
	return lostValue(lost)
}

// room is how many more fields the form of a template takes.
// ponytail: counted before the work on the file, so fields that somebody adds meanwhile can put the form
// over the limit, and the editor then asks to remove some.
func room(content docform.Form) int { return max(docform.MaxFields-len(content.Fields), 0) }

// widgetsOf are the widgets that the pages lose, because a field of the template takes their place.
func widgetsOf(fields []form.Field) []engine.Annot {
	var widgets []engine.Annot
	for _, f := range fields {
		for _, place := range f.Places {
			widgets = append(widgets, place.Annot)
		}
	}
	return widgets
}

// templateFields are the fields on the stored pages, whose order is that of the pages of the files.
// They belong to no signer yet.
func templateFields(found []fileField, pages []docform.Page) []docform.Field {
	fields := make([]docform.Field, len(found))
	for n, in := range found {
		f := docform.Field{
			ID: uuid.NewV4().String(), Type: in.Type,
			Name: docform.CutName(in.Label), ExternalName: docform.CutExternalName(in.Name),
			Required: in.Required, Default: in.Value,
			Translations: map[string]string{}, Options: []docform.Option{}, Rules: []docform.Rule{},
			Look: docform.Look{Format: in.format, Methods: []string{}, Reasons: []string{}},
		}
		if f.Name == "" {
			f.Name = docform.CutName(in.Name)
		}
		// What a field without an answer of the author holds in the editor.
		switch {
		case f.Default != nil:
		case f.Type == docform.TypeMultiple:
			f.Default = []any{}
		default:
			f.Default = ""
		}
		setLook(&f)
		for _, label := range in.Options {
			f.Options = append(f.Options, docform.Option{ID: uuid.NewV4().String(), Label: label})
		}
		for _, at := range in.Places {
			place := docform.Place{PageID: pages[at.Page].ID, X: at.Rect.X, Y: at.Rect.Y, W: at.Rect.W, H: at.Rect.H, Cells: in.Cells}
			if at.Option >= 0 {
				place.OptionID = f.Options[at.Option].ID
			}
			f.Places = append(f.Places, place)
		}
		fields[n] = f
	}
	return fields
}

// setLook gives the field what the editor gives a new one of its type.
func setLook(f *docform.Field) {
	switch f.Type {
	case docform.TypeNumber:
		f.Check.Kind = docform.CheckNumber
	case docform.TypeSignature, docform.TypeInitials:
		f.Look.Methods = []string{docform.MethodDrawn, docform.MethodTyped, docform.MethodUpload}
		f.Look.ShowID = true
	case docform.TypeStamp:
		f.Look.Methods = []string{docform.MethodUpload}
		f.Look.ShowID, f.Look.WithLogo = true, true
	}
}
