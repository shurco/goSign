package pdfimport

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"
	"uuid"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/pdf/form"
)

// warningFields means that the file has a form whose fields did not become fields of the template: its
// pages show them as they were.
const warningFields = "fields_not_imported"

// NoFields as the room of an import keeps the forms on the pages without a warning: there is nobody to
// give their fields to.
const NoFields = -1

// maxValue is how many characters a value of a form may have to become the value of a field.
const maxValue = 10_000

// formFields reads the fields of the file that become fields of a template, at most room of them. A field
// that is not among them stays a part of its page: a read-only one, which nobody could fill, and one whose
// value or places a field of a template cannot hold. skipped tells that the fields were too many.
func (i *Importer) formFields(ctx context.Context, data []byte, room int) (fields []form.Field, skipped bool, err error) {
	if room < 0 {
		return nil, false, nil
	}
	fields, err = form.Fields(ctx, i.engine, data)
	if errors.Is(err, engine.ErrTooManyFields) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	fields = slices.DeleteFunc(fields, func(f form.Field) bool {
		value, _ := f.Value.(string)
		return f.ReadOnly || utf8.RuneCountInString(value) > maxValue || len(f.Places) > docform.MaxPages
	})
	if len(fields) > room {
		return nil, true, nil
	}
	return fields, false, nil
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
func templateFields(found []form.Field, pages []docform.Page) []docform.Field {
	fields := make([]docform.Field, len(found))
	for n, in := range found {
		f := docform.Field{
			ID: uuid.NewV4().String(), Type: in.Type,
			Name: docform.CutName(in.Label), ExternalName: docform.CutExternalName(in.Name),
			Required: in.Required, Default: in.Value,
			Translations: map[string]string{}, Options: []docform.Option{}, Rules: []docform.Rule{},
			Look: docform.Look{Methods: []string{}, Reasons: []string{}},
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
		if f.Type == docform.TypeSignature {
			// Forms seldom mark it required, and a signature that can be skipped is not what the field is for.
			f.Required = true
			f.Look.Methods = []string{docform.MethodDrawn, docform.MethodTyped, docform.MethodUpload}
			f.Look.ShowID = true
		}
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

// Assign adds the fields to the form for its first signer, who is added if the form has none. The name of
// such a signer is empty: the screens name them in the language of their reader.
func Assign(content *docform.Form, fields []docform.Field) {
	if len(fields) == 0 {
		return
	}
	if len(content.Roles) == 0 {
		content.Roles = []docform.Role{{ID: uuid.NewV4().String()}}
	}
	for n := range fields {
		fields[n].RoleID = content.Roles[0].ID
	}
	content.Fields = append(content.Fields, fields...)
}
