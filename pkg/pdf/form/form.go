// Package form reads the fields of PDF forms (AcroForm).
package form

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/shurco/firmisto/pkg/pdf/engine"
)

// Types of fields. They are the words of internal/docform.
const (
	Text      = "text"
	Cells     = "cells"
	Checkbox  = "checkbox"
	Radio     = "radio"
	Select    = "select"
	Multiple  = "multiple"
	Signature = "signature"
)

// maxCells is the largest number of cells of a field; a text with more stays a text.
const maxCells = 40

// Field is one field of a form, wherever it stands.
type Field struct {
	Name     string // the technical one, "a.b.c"
	Label    string // the tooltip
	Type     string
	Options  []string // of radio, select and multiple
	Required bool
	ReadOnly bool
	Value    any // a string, a bool of a check box or a []any of strings of a multiple list; nil without one
	Cells    int // of a cells field
	Places   []Place
}

// Place is one widget of a field.
type Place struct {
	engine.Annot // its page counts from 0
	Rect         engine.Box
	Option       int // the choice of Options that a radio button stands for, -1 for none
}

// Fields returns the fields of the file in the order in which they first stand on its pages. Push buttons
// and widgets that a viewer does not show are not among them. left tells that a field that somebody could fill
// is not among them either: it stays a part of its page. engine.ErrTooManyFields if the form is too large to read.
func Fields(ctx context.Context, eng *engine.Engine, data []byte) (fields []Field, left bool, err error) {
	var widgets []engine.Widget
	err = eng.Do(ctx, data, func(d *engine.Doc) (err error) {
		widgets, err = d.Widgets()
		return err
	})
	if err != nil {
		return nil, false, err
	}
	for _, group := range byName(widgets) {
		field, ok := fieldOf(group)
		if ok {
			fields = append(fields, field)
		}
		left = left || !ok && !field.ReadOnly
	}
	return fields, left, nil
}

// byName puts the widgets of one field together. A widget without a name is a field of its own.
func byName(widgets []engine.Widget) [][]engine.Widget {
	type key struct {
		name string
		kind engine.WidgetType
	}
	var groups [][]engine.Widget
	at := map[key]int{}
	for _, w := range widgets {
		k := key{w.Name, w.Type}
		if n, found := at[k]; found && w.Name != "" {
			groups[n] = append(groups[n], w)
			continue
		}
		at[k] = len(groups)
		groups = append(groups, []engine.Widget{w})
	}
	return groups
}

// fieldOf is the field of the widgets. It is false for a list that offers nothing, and for a widget whose
// look a field of a template would lose: such a widget stays a part of its page.
func fieldOf(widgets []engine.Widget) (Field, bool) {
	first := widgets[0]
	f := Field{
		Name: line(first.Name), Label: line(first.Label),
		Required: first.Required, ReadOnly: first.ReadOnly,
	}
	for _, w := range widgets {
		f.Places = append(f.Places, Place{Annot: w.Annot, Rect: w.Box, Option: -1})
	}

	// Without a value and with nothing chosen, what is drawn is all that the reader sees of it.
	if slices.ContainsFunc(widgets, func(w engine.Widget) bool { return w.Drawn && len(w.Selected) == 0 }) {
		return f, false
	}

	switch first.Type {
	case engine.WidgetText:
		f.text(first)
	case engine.WidgetCheckbox, engine.WidgetRadio:
		// Check boxes of one name that stand for different values exclude each other, like radio buttons.
		distinct := slices.ContainsFunc(widgets, func(w engine.Widget) bool { return w.Export != first.Export })
		if first.Type == engine.WidgetCheckbox && !distinct {
			f.Type = Checkbox
			f.Value = slices.ContainsFunc(widgets, func(w engine.Widget) bool { return w.Checked })
		} else {
			f.radio(widgets)
		}
	case engine.WidgetCombo, engine.WidgetList:
		return f, f.list(first)
	case engine.WidgetSignature:
		f.Type = Signature
	}
	return f, true
}

func (f *Field) text(w engine.Widget) {
	f.Type = Text
	if w.Comb && w.MaxLen >= 1 && w.MaxLen <= maxCells {
		f.Type, f.Cells = Cells, w.MaxLen
	}
	if value := clean(w.Value); value != "" {
		f.Value = value
	}
}

// radio makes one choice of the values of the buttons. Buttons with the same value are one choice.
func (f *Field) radio(widgets []engine.Widget) {
	f.Type = Radio
	at := map[string]int{}
	for i, w := range widgets {
		label := line(w.Export)
		if label == "" {
			label = strconv.Itoa(i + 1)
		}
		n, found := at[label]
		if !found {
			n = len(f.Options)
			at[label] = n
			f.Options = append(f.Options, label)
		}
		f.Places[i].Option = n
		if w.Checked {
			f.Value = label
		}
	}
}

// list is a drop-down or a list box. It is false if there is nothing to choose.
func (f *Field) list(w engine.Widget) bool {
	f.Type = Select
	if w.MultiSelect {
		f.Type = Multiple
	}
	labels := make([]string, len(w.Options))
	seen := map[string]bool{}
	for i, option := range w.Options {
		labels[i] = line(option)
		if labels[i] != "" && !seen[labels[i]] {
			seen[labels[i]] = true
			f.Options = append(f.Options, labels[i])
		}
	}

	var chosen []any
	for _, i := range w.Selected {
		if i >= 0 && i < len(labels) && labels[i] != "" {
			chosen = append(chosen, labels[i])
		}
	}
	typed := line(w.Value)
	switch {
	case w.MultiSelect:
		if len(chosen) > 0 {
			f.Value = chosen
		}
	case len(chosen) > 0:
		f.Value = chosen[0]
	case seen[typed]:
		f.Value = typed
	}
	// A value that is no choice, such as a text that the author has typed into a drop-down, is what the page
	// shows. The field could not hold it.
	// ponytail: PDFium tells only the first value of a list with several answers, so a later one that is no
	// choice is not seen.
	return len(f.Options) > 0 && (typed == "" || seen[typed] || len(chosen) > 0)
}

// clean drops what a text of a document cannot keep: broken UTF-8 and control characters other than
// line breaks and tabs. The database refuses a zero byte.
func clean(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
}

// line is a text of one line.
func line(s string) string {
	return strings.TrimSpace(strings.Join(strings.FieldsFunc(clean(s), func(r rune) bool { return r == '\n' || r == '\t' }), " "))
}
