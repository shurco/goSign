package docform

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/shurco/gosign/internal/models"
)

// The old editor and the old signing page work with models.Template. This file and legacy_to.go
// translate it both ways until they are gone.

const (
	oldAnyMethod      = "any"
	defaultCells      = 6            // of the signing page
	defaultDateFormat = "DD/MM/YYYY" // of the signing page and of the PDF
)

// oldMethods are the values of preferences.format of a signature.
var oldMethods = map[string][]string{
	oldAnyMethod:      {MethodDrawn, MethodTyped, MethodUpload},
	"drawn":           {MethodDrawn},
	"typed":           {MethodTyped},
	"upload":          {MethodUpload},
	"drawn_or_typed":  {MethodDrawn, MethodTyped},
	"drawn_or_upload": {MethodDrawn, MethodUpload},
}

// FromTemplate builds the form of a template. The caller adds what a template does not
// have: Timezone, the hashes of the pages, and Locale if it is empty.
func FromTemplate(t *models.Template) Form {
	form := Form{Version: Version, Title: t.Name, Locale: t.DefaultLocale}
	for _, submitter := range t.Submitters {
		form.Roles = append(form.Roles, Role{ID: submitter.ID, Name: submitter.Name})
	}
	// Every attachment of a template is a single page.
	for _, page := range t.Schema {
		form.Pages = append(form.Pages, Page{ID: page.AttachmentID, FileID: page.AttachmentID, Name: page.Name})
	}
	for _, field := range uniqueFields(t.Fields) {
		// The form fields of an uploaded PDF belong to nobody: no signer sees them.
		if slices.ContainsFunc(form.Roles, func(role Role) bool { return role.ID == field.SubmitterID }) {
			form.Fields = append(form.Fields, fromField(field))
		}
	}
	return form
}

// uniqueFields repairs templates with repeated ids as dedupeFields of the browser does:
// one field per id at the place of the first, the variant with the most areas. A field without an id
// stays as it is.
func uniqueFields(fields []models.Field) []models.Field {
	var unique []models.Field
	index := map[string]int{}
	for _, field := range fields {
		i, seen := index[field.ID]
		if !seen || field.ID == "" {
			index[field.ID] = len(unique)
			unique = append(unique, field)
		} else if len(field.Areas) > len(unique[i].Areas) {
			unique[i] = field
		}
	}
	return unique
}

func fromField(old models.Field) Field {
	field := Field{
		ID: old.ID, Type: string(old.Type), RoleID: old.SubmitterID,
		Name:         cmp.Or(old.Label, old.Name),
		Translations: old.Translations,
		Hint:         Hint{Title: old.Title, Text: old.Description},
		Required:     old.Required, ReadOnly: old.Readonly,
	}
	if old.Type == models.FieldTypeMultiSelect {
		field.Type = TypeMultiple
	}
	field.Default = fromDefault(field.Type, old.DefaultValue)
	for i, option := range old.Options {
		label := option.Value
		if strings.TrimSpace(label) == "" {
			label = fmt.Sprintf("Option %d", i+1) // as in the editor and in the PDF
		}
		field.Options = append(field.Options, Option{ID: option.ID, Label: label})
	}
	if old.Validation != nil {
		field.Check = fromValidation(field.Type, *old.Validation)
	}
	if old.Preferences == nil {
		old.Preferences = &models.FieldPreferences{}
	}
	field.Look = fromPreferences(field, *old.Preferences)
	for _, group := range old.ConditionGroups {
		field.Rules = append(field.Rules, fromGroup(group))
	}
	for _, area := range old.Areas {
		if area != nil {
			field.Places = append(field.Places, fromArea(field.Type, *area))
		}
	}
	return field
}

// fromDefault gives the default the type that the signing page works with.
func fromDefault(kind string, value any) any {
	if value == nil {
		return nil
	}
	switch kind {
	case TypeSignature, TypeInitials, TypeStamp, TypeImage, TypeFile:
		return nil
	case TypeCheckbox:
		if value == true || value == "true" {
			return true
		}
		return nil
	case TypeMultiple:
		list, isList := value.([]any)
		if !isList && strings.TrimSpace(textOf(value)) != "" {
			list = []any{value}
		}
		if len(list) == 0 {
			return nil
		}
		labels := make([]any, len(list))
		for i, item := range list {
			labels[i] = textOf(item)
		}
		return labels
	case TypeRadio, TypeSelect:
		if label := textOf(value); strings.TrimSpace(label) != "" {
			return label // with its spaces, as the option has it
		}
		return nil
	}
	if text := strings.TrimSpace(textOf(value)); text != "" {
		return text
	}
	return nil
}

// fromValidation takes Min and Max only for a number. The old editor keeps them when the field becomes
// a text, and shows them nowhere.
func fromValidation(kind string, old models.FieldValidation) Check {
	check := Check{Pattern: old.Pattern, Message: old.Message}
	if kind == TypeNumber {
		check.Min, check.Max = old.Min, old.Max
	}
	if step := numberOf(old.Step); step > 0 && !math.IsInf(step, 0) { // "any" is not a step
		check.Step = &step
	}
	switch {
	case kind == TypeNumber && (check.Min != nil || check.Max != nil || check.Step != nil):
		check.Kind = CheckNumber
	case check.Pattern != "":
		check.Kind = CheckPattern
	}
	return check
}

func fromPreferences(field Field, old models.FieldPreferences) Look {
	look := Look{
		Format: old.Format, Size: old.FontSize, Color: old.Color, Style: old.FontType, Align: old.Align,
		ShowID: old.WithSignatureID, WithLogo: old.WithLogo, Reasons: old.Reasons,
	}
	switch field.Type {
	case TypeSignature, TypeInitials:
		methods, known := oldMethods[old.Format]
		if !known { // none, or the format of the type that the field had before
			methods = oldMethods[oldAnyMethod]
		}
		look.Format, look.Methods = "", slices.Clone(methods)
	case TypeStamp:
		look.Format, look.Methods = "", []string{MethodUpload}
	case TypeDate:
		look.Format = cmp.Or(old.Format, defaultDateFormat)
	}
	return look
}

func fromGroup(old models.FieldConditionGroup) Rule {
	rule := Rule{Action: string(old.Action), Match: MatchAny}
	if old.Logic == models.LogicAND {
		rule.Match = MatchAll
	}
	for _, condition := range old.Conditions {
		rule.When = append(rule.When, Condition{FieldID: condition.FieldID, Op: string(condition.Operator), Value: condition.Value})
	}
	return rule
}

func fromArea(kind string, old models.Areas) Place {
	place := Place{PageID: old.AttachmentID, X: old.X, Y: old.Y, W: old.W, H: old.H}
	if old.OptionID != nil {
		place.OptionID = *old.OptionID
	}
	if kind == TypeCells {
		place.Cells = cellCount(old)
		// The cells may end before the area does, a place is as wide as its cells.
		if old.CellW != nil && *old.CellW > 0 {
			place.W = min(old.W, float64(place.Cells)**old.CellW)
		}
	}
	return place
}

// cellCount is getCellCount of the signing page: as many cells as fit with a quarter of one left.
func cellCount(area models.Areas) int {
	if area.CellCount != nil && *area.CellCount > 0 {
		return *area.CellCount
	}
	if area.CellW == nil || *area.CellW <= 0 || area.W <= 0 {
		return defaultCells
	}
	return int(max(1, math.Ceil(area.W / *area.CellW - 1.25)))
}
