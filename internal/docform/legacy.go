package docform

import (
	"slices"
	"strconv"

	"github.com/shurco/gosign/internal/models"
)

// The old pages of sending and of signing read models.Template. This file gives them a form in that shape
// until they are gone. Nobody writes the old shape any more.

const oldAnyMethod = "any"

// oldMethods are the values of preferences.format of a signature.
var oldMethods = map[string][]string{
	oldAnyMethod:      {MethodDrawn, MethodTyped, MethodUpload},
	"drawn":           {MethodDrawn},
	"typed":           {MethodTyped},
	"upload":          {MethodUpload},
	"drawn_or_typed":  {MethodDrawn, MethodTyped},
	"drawn_or_upload": {MethodDrawn, MethodUpload},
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
	// The client chooses the order, and another order must not allow more. The lists of oldMethods are sorted.
	used := slices.Compact(slices.Sorted(slices.Values(field.Look.Methods)))
	for format, methods := range oldMethods {
		if slices.Equal(methods, used) {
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
