package docform

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// An author has not finished this form, and it is stored.
func TestCheckShape_Unfinished(t *testing.T) {
	require.Empty(t, Form{Version: Version}.CheckShape(), "an empty template")

	choice := placed("c", "r1", TypeRadio)
	bare := Field{ID: "t", RoleID: "r1", Type: TypeText, Required: true, ReadOnly: true}
	require.Empty(t, testForm(choice, bare).CheckShape(), "no options, no place, no value, a signer without fields")

	edge := placed("e", "r1", TypeText)
	edge.Places = []Place{{PageID: "p1", X: 0.666667, Y: 0.9, W: 0.333334, H: 0.1}} // rounded to six digits
	require.Empty(t, testForm(edge).CheckShape())
}

func TestCheckShape_Problems(t *testing.T) {
	at := func(place Place) Form {
		field := placed("f", "r1", TypeText)
		field.Places = []Place{place}
		return testForm(field)
	}
	with := func(change func(*Form)) Form {
		form := testForm(placed("f", "r1", TypeText))
		change(&form)
		return form
	}
	pattern := placed("f", "r1", TypeText)
	pattern.Check.Pattern = "("
	option := placed("f", "r1", TypeRadio)
	option.Places[0].OptionID = "gone"
	twice := placed("f", "r1", TypeRadio)
	twice.Options = []Option{{ID: "o", Label: "A"}, {ID: "o", Label: "B"}}

	cells := at(Place{PageID: "p1", W: 0.1, H: 0.1, Cells: maxCells + 1})
	method := placed("f", "r1", TypeSignature)
	method.Look.Methods = []string{MethodDrawn, "fax"}
	long := placed("f", "r1", TypeText)
	long.Name = strings.Repeat("я", maxName+1)
	crowd := func(change func(*Field)) Form {
		field := placed("f", "r1", TypeText)
		change(&field)
		return testForm(field)
	}

	for name, tt := range map[string]struct {
		form Form
		code string
	}{
		"a flag for a text": {crowd(func(f *Field) { f.Default = true }), ProblemDefault},
		"a list for a text": {crowd(func(f *Field) { f.Default = []any{"a"} }), ProblemDefault},
		"a text for a flag": {crowd(func(f *Field) { f.Type, f.Default = TypeCheckbox, "false" }), ProblemDefault},
		"an object":         {crowd(func(f *Field) { f.Default = map[string]any{} }), ProblemDefault},
		"version":           {with(func(f *Form) { f.Version = 2 }), ProblemVersion},
		"type":              {testForm(placed("f", "r1", "payment")), ProblemUnknownType},
		"field without id":  {testForm(placed("", "r1", TypeText)), ProblemNoID},
		"field twice":       {testForm(placed("f", "r1", TypeText), placed("f", "r1", TypeText)), ProblemRepeatedField},
		"role":              {testForm(placed("f", "r9", TypeText)), ProblemUnknownRole},
		"role twice":        {with(func(f *Form) { f.Roles = append(f.Roles, f.Roles[0]) }), ProblemRepeatedRole},
		"page":              {at(Place{PageID: "p9", W: 0.1, H: 0.1}), ProblemUnknownPage},
		"page twice":        {with(func(f *Form) { f.Pages = []Page{f.Pages[0], f.Pages[0]} }), ProblemRepeatedPage},
		"page without file": {with(func(f *Form) { f.Pages = []Page{{ID: "p1"}} }), ProblemNoID},
		"option of a place": {testForm(option), ProblemUnknownOption},
		"option twice":      {testForm(twice), ProblemSameOption},
		"left of the page":  {at(Place{PageID: "p1", X: -0.1, W: 0.1, H: 0.1}), ProblemInvalidPlace},
		"right of the page": {at(Place{PageID: "p1", X: 0.95, W: 0.1, H: 0.1}), ProblemInvalidPlace},
		"below the page":    {at(Place{PageID: "p1", Y: 1, W: 0.1, H: 0.1}), ProblemInvalidPlace},
		"no width":          {at(Place{PageID: "p1", H: 0.1}), ProblemInvalidPlace},
		"signature nowhere": {testForm(Field{ID: "f", RoleID: "r1", Type: TypeSignature}), ProblemNoPlace},
		"stamp nowhere":     {testForm(Field{ID: "f", RoleID: "r1", Type: TypeStamp}), ProblemNoPlace},
		"pattern":           {testForm(pattern), ProblemPattern},
		"rule about nobody": {testForm(placed("f", "r1", TypeText, showIf("gone"))), ProblemUnknownField},
		"rule about itself": {testForm(placed("f", "r1", TypeText, showIf("f"))), ProblemCycle},
		"rules in a circle": {testForm(placed("a", "r1", TypeText, showIf("b")), placed("b", "r1", TypeText, showIf("c")), placed("c", "r1", TypeText, showIf("a"))), ProblemCycle},
		"operator":          {testForm(placed("a", "r1", TypeText), placed("b", "r1", TypeText, Rule{Action: ActionShow, Match: MatchAll, When: []Condition{{FieldID: "a", Op: "matches"}}})), ProblemUnknownOp},
		"too many pages":    {with(func(f *Form) { f.Pages = make([]Page, MaxPages+1) }), ProblemTooMany},
		"too many fields":   {with(func(f *Form) { f.Fields = make([]Field, MaxFields+1) }), ProblemTooMany},
		"too many signers":  {with(func(f *Form) { f.Roles = make([]Role, MaxRoles+1) }), ProblemTooMany},
		"too many places":   {crowd(func(f *Field) { f.Places = make([]Place, maxPlaces+1) }), ProblemTooMany},
		"too many options":  {crowd(func(f *Field) { f.Options = make([]Option, maxOptions+1) }), ProblemTooMany},
		"too many rules":    {crowd(func(f *Field) { f.Rules = make([]Rule, maxRules+1) }), ProblemTooMany},
		"too many conditions": {crowd(func(f *Field) {
			f.Rules = []Rule{{When: make([]Condition, maxConditions)}, {When: make([]Condition, 1)}}
		}), ProblemTooMany},
		"long name":      {testForm(long), ProblemLongName},
		"too many cells": {cells, ProblemInvalidPlace},
		"method":         {testForm(method), ProblemUnknownMethod},
	} {
		t.Run(name, func(t *testing.T) {
			problems := tt.form.CheckShape()

			require.NotEmpty(t, problems)
			for _, problem := range problems {
				require.Equal(t, tt.code, problem.Code, problem.Message)
			}
		})
	}
}

// The limits hold for every form. The rest of CheckShape is about a template.
func TestCheckLimits(t *testing.T) {
	require.Empty(t, Form{Fields: []Field{{}, {}}}.CheckLimits(), "no version, no id, no type")

	for name, form := range map[string]Form{
		"fields": {Fields: make([]Field, MaxFields+1)},
		"name":   {Fields: []Field{{Name: strings.Repeat("a", maxName+1)}}},
		"cells":  {Fields: []Field{{Places: []Place{{Cells: maxCells + 1}}}}},
	} {
		require.Len(t, form.CheckLimits(), 1, name)
	}
}

func TestSetPages(t *testing.T) {
	both := placed("both", "r1", TypeText)
	both.Places = append(both.Places, Place{PageID: "p2", W: 0.1, H: 0.1})
	second := placed("second", "r1", TypeText)
	second.Places = []Place{{PageID: "p2", W: 0.1, H: 0.1}}
	bare := Field{ID: "bare", RoleID: "r1", Type: TypeText}
	ruled := placed("ruled", "r1", TypeText, showIf("second"), showIf("second", "both"))
	form := testForm(both, second, bare, ruled)

	form.SetPages([]Page{{ID: "p1", FileID: "p1"}})

	require.Len(t, form.Fields, 3, "the field of the page that is gone goes too")
	require.Len(t, form.Fields[0].Places, 1)
	require.Equal(t, "bare", form.Fields[1].ID, "a field without places stays")
	require.Equal(t, []Rule{showIf("both")}, form.Fields[2].Rules)
	require.Empty(t, form.CheckShape())
}

func TestTidy(t *testing.T) {
	field := placed("f", "r1", TypeText)
	field.Places = []Place{{PageID: "p1", X: 1.0 / 3, Y: 0.1, W: 0.2, H: 0.1}}
	form := testForm(field)
	form.Title, form.Timezone = "Old name", "UTC"

	form.Tidy()

	require.Equal(t, 0.333333, form.Fields[0].Places[0].X)
	require.Empty(t, form.Title)
	require.Empty(t, form.Timezone)
}

func TestByField(t *testing.T) {
	require.Equal(t, map[string]string{"": "a; c", "f": "b"}, ByField([]Problem{{Message: "a"}, {FieldID: "f", Message: "b"}, {Message: "c"}}))
}
