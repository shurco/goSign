package docform

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/shurco/gosign/internal/models"
)

// The old editor and the old signing page work with models.Template. This file translates
// it both ways until they are gone.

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
// one field per id at the place of the first, the variant with the most areas.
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
	}
	if text := strings.TrimSpace(textOf(value)); text != "" {
		return text
	}
	return nil
}

func fromValidation(kind string, old models.FieldValidation) Check {
	check := Check{Min: old.Min, Max: old.Max, Pattern: old.Pattern, Message: old.Message}
	if step := numberOf(old.Step); step > 0 && !math.IsInf(step, 0) { // "any" is not a step
		check.Step = &step
	}
	limited := check.Min != nil || check.Max != nil
	switch {
	case kind == TypeNumber && (limited || check.Step != nil):
		check.Kind = CheckNumber
	case check.Pattern != "":
		check.Kind = CheckPattern
	case limited:
		check.Kind = CheckLength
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
		look.Format, look.Methods = "", slices.Clone(oldMethods[cmp.Or(old.Format, oldAnyMethod)])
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

// ToTemplate gives the form to the old pages. It has no Documents: the previews of the
// pages are not in the form.
func ToTemplate(f Form) *models.Template {
	template := &models.Template{
		Name: f.Title, DefaultLocale: f.Locale,
		Submitters: []models.Submitter{}, Fields: []models.Field{},
		Schema: []models.Schema{}, Documents: []models.Document{},
	}
	for i, role := range f.Roles {
		template.Submitters = append(template.Submitters, models.Submitter{ID: role.ID, Name: role.Name, Order: i})
	}
	files := map[string]string{}
	for _, page := range f.Pages {
		files[page.ID] = page.FileID
		template.Schema = append(template.Schema, models.Schema{AttachmentID: page.FileID, Name: page.Name})
	}
	for _, field := range f.Fields {
		template.Fields = append(template.Fields, toField(field, files))
	}
	return template
}

func toField(field Field, files map[string]string) models.Field {
	old := models.Field{
		ID: field.ID, Type: models.FieldType(field.Type), SubmitterID: field.RoleID,
		Name:         field.Name,
		Translations: field.Translations,
		Title:        field.Hint.Title, Description: field.Hint.Text,
		Required: field.Required, Readonly: field.ReadOnly,
		DefaultValue: field.Default,
		Validation: &models.FieldValidation{
			Min: field.Check.Min, Max: field.Check.Max, Pattern: field.Check.Pattern, Message: field.Check.Message,
		},
		Preferences: &models.FieldPreferences{
			Format: toFormat(field), FontSize: field.Look.Size, Color: field.Look.Color, FontType: field.Look.Style,
			Align: field.Look.Align, WithSignatureID: field.Look.ShowID, WithLogo: field.Look.WithLogo, Reasons: field.Look.Reasons,
		},
	}
	if field.Check.Step != nil {
		old.Validation.Step = strconv.FormatFloat(*field.Check.Step, 'f', -1, 64)
	}
	for _, option := range field.Options {
		old.Options = append(old.Options, models.FieldOption{ID: option.ID, Value: option.Label})
	}
	for _, rule := range field.Rules {
		old.ConditionGroups = append(old.ConditionGroups, toGroup(rule))
	}
	for _, place := range field.Places {
		old.Areas = append(old.Areas, toArea(place, files))
	}
	return old
}

func toFormat(field Field) string {
	if field.Type == TypeStamp {
		return ""
	}
	if field.Type != TypeSignature && field.Type != TypeInitials {
		return field.Look.Format
	}
	for format, methods := range oldMethods {
		if slices.Equal(methods, field.Look.Methods) {
			return format
		}
	}
	return oldAnyMethod // the old page has no other combinations
}

func toGroup(rule Rule) models.FieldConditionGroup {
	group := models.FieldConditionGroup{Logic: models.LogicOR, Action: models.ConditionAction(rule.Action)}
	if rule.Match == MatchAll {
		group.Logic = models.LogicAND
	}
	for _, condition := range rule.When {
		group.Conditions = append(group.Conditions, models.FieldCondition{
			FieldID: condition.FieldID, Operator: models.ConditionOperator(condition.Op), Value: condition.Value,
		})
	}
	return group
}

func toArea(place Place, files map[string]string) *models.Areas {
	area := &models.Areas{AttachmentID: files[place.PageID], X: place.X, Y: place.Y, W: place.W, H: place.H}
	if place.OptionID != "" {
		area.OptionID = &place.OptionID
	}
	if place.Cells > 0 {
		area.CellCount = &place.Cells
	}
	return area
}
