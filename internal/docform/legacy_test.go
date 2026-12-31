package docform

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/shurco/gosign/internal/models"
)

func TestToTemplate(t *testing.T) {
	form := testForm(placed("s", "r2", TypeSignature))
	form.Pages = []Page{{ID: "p1", FileID: "file1", Name: "page 1"}}
	template := ToTemplate(form)

	require.Equal(t, []models.Schema{{AttachmentID: "file1", Name: "page 1"}}, template.Schema)
	require.Equal(t, "file1", template.Fields[0].Areas[0].AttachmentID)
	require.Equal(t, "r2", template.Fields[0].SubmitterID)
	require.Equal(t, 1, template.Submitters[1].Order)

	// The page replaces its own empty lists by those of the answer: null breaks it.
	empty, err := json.Marshal(ToTemplate(Form{}))
	require.NoError(t, err)
	for _, key := range []string{"submitters", "fields", "schema", "documents"} {
		require.Contains(t, string(empty), `"`+key+`":[]`)
	}
}

// What the old pages read of a field: the words of their preferences, their cells, options and groups.
func TestToTemplate_Field(t *testing.T) {
	step := 0.5
	field := placed("f", "r1", TypeSignature, showIf("other"))
	field.Hint = Hint{Title: "Where", Text: "Your city"}
	field.Options = []Option{{ID: "o1", Label: "Yes"}}
	field.Check = Check{Pattern: "^B", Message: "Starts with B", Step: &step}
	field.Look = Look{Size: 14, Style: "bold", Methods: []string{MethodDrawn, MethodTyped}, ShowID: true}
	field.Places[0].OptionID, field.Places[0].Cells = "o1", 8

	old := ToTemplate(testForm(field)).Fields[0]

	require.Equal(t, "Where", old.Title)
	require.Equal(t, "Your city", old.Description)
	require.Equal(t, models.FieldOptions{{ID: "o1", Value: "Yes"}}, old.Options)
	require.Equal(t, "0.5", old.Validation.Step)
	require.Equal(t, "^B", old.Validation.Pattern)
	require.Equal(t, "drawn_or_typed", old.Preferences.Format)
	require.Equal(t, 14, old.Preferences.FontSize)
	require.True(t, old.Preferences.WithSignatureID)
	require.Equal(t, "o1", *old.Areas[0].OptionID)
	require.Equal(t, 8, *old.Areas[0].CellCount)
	require.Equal(t, models.FieldConditionGroup{
		Logic: models.LogicAND, Action: models.ActionShow,
		Conditions: []models.FieldCondition{{FieldID: "other", Operator: models.ConditionEquals, Value: "yes"}},
	}, old.ConditionGroups[0])
}

// The order of the methods is the one of the client. Another order must not allow more methods.
func TestToTemplate_Methods(t *testing.T) {
	for want, methods := range map[string][]string{
		"drawn_or_upload": {MethodUpload, MethodDrawn},
		"drawn_or_typed":  {MethodTyped, MethodDrawn, MethodTyped},
		"typed":           {MethodTyped, MethodTyped},
		oldAnyMethod:      nil,
	} {
		field := placed("s", "r1", TypeSignature)
		field.Look.Methods = slices.Clone(methods)

		require.Equal(t, want, ToTemplate(testForm(field)).Fields[0].Preferences.Format, methods)
		require.Equal(t, methods, field.Look.Methods, "the form stays as it was")
	}
}
