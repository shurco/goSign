package docform

import (
	"testing"

	"github.com/stretchr/testify/require"
)

var testPages = []Page{{ID: "p1", FileID: "p1"}}

// placed is a field that has no problems of its own.
func placed(id, roleID, kind string, rules ...Rule) Field {
	return Field{ID: id, Name: "Name of " + id, RoleID: roleID, Type: kind, Places: []Place{{PageID: "p1", W: 0.1, H: 0.1}}, Rules: rules}
}

func showIf(fieldIDs ...string) Rule {
	rule := Rule{Action: ActionShow, Match: MatchAll}
	for _, id := range fieldIDs {
		rule.When = append(rule.When, Condition{FieldID: id, Op: OpEquals, Value: "yes"})
	}
	return rule
}

func testForm(fields ...Field) Form {
	return Form{Version: Version, Roles: []Role{{ID: "r1", Name: "First"}, {ID: "r2", Name: "Second"}}, Pages: testPages, Fields: fields}
}

// found is a problem without its text.
type found struct{ code, field, role string }

func problemsOf(form Form, positions map[string]int) []found {
	var list []found
	for _, p := range form.Check(positions) {
		list = append(list, found{p.Code, p.FieldID, p.RoleID})
	}
	return list
}

func TestCheck_UnknownType(t *testing.T) {
	problems := testForm(placed("pay", "r1", "payment"), placed("s", "r2", TypeSignature)).Check(nil)

	require.Len(t, problems, 1)
	require.Equal(t, ProblemUnknownType, problems[0].Code)
	require.Equal(t, "pay", problems[0].FieldID)
	require.Contains(t, problems[0].Message, "Name of pay")
	require.Contains(t, problems[0].Message, "payment")
}

func TestCheck_LookaheadPattern(t *testing.T) {
	password := placed("a", "r1", TypeText)
	password.Check = Check{Kind: CheckPattern, Pattern: `^(?=.*\d).+$`}
	problems := testForm(password, placed("s", "r2", TypeSignature)).Check(nil)

	require.Len(t, problems, 1)
	require.Equal(t, ProblemPattern, problems[0].Code)
	require.Equal(t, "a", problems[0].FieldID)
	require.Contains(t, problems[0].Message, "Name of a")
}

func TestCheck_AllProblemsAtOnce(t *testing.T) {
	noPlace := placed("no-place", "r1", TypeText)
	noPlace.Places = nil
	lostPage := placed("lost-page", "r1", TypeText)
	lostPage.Places[0].PageID = "removed"
	file := placed("file", "r1", TypeFile)
	file.Places = nil // not a problem: the editor adds it without a place

	form := testForm(
		noPlace, lostPage, file,
		placed("stranger", "r9", TypeText),
		placed("lost-rule", "r1", TypeText, showIf("", "removed", "removed")),
		placed("self", "r1", TypeText, showIf("self")),
		placed("x", "r1", TypeText, showIf("y")),
		placed("y", "r1", TypeText, showIf("z")),
		placed("z", "r1", TypeText, showIf("x")),
		placed("to-cycle", "r1", TypeText, showIf("x")), // leads to a cycle, is not in it
	)

	require.Equal(t, []found{
		{ProblemRoleNoFields, "", "r2"},
		{ProblemNoPlace, "no-place", ""},
		{ProblemNoPlace, "lost-page", ""},
		{ProblemUnknownRole, "stranger", ""},
		{ProblemUnknownField, "lost-rule", ""},
		{ProblemUnknownField, "lost-rule", ""},
		{ProblemCycle, "self", ""},
		{ProblemCycle, "x", ""},
		{ProblemCycle, "y", ""},
		{ProblemCycle, "z", ""},
	}, problemsOf(form, nil))
}

func TestCheck_Content(t *testing.T) {
	two, five := 2.0, 5.0
	limits := placed("limits", "r1", TypeNumber)
	limits.Check = Check{Min: &five, Max: &two}
	readOnly := func(id, kind string, value any) Field {
		field := placed(id, "r2", kind)
		field.ReadOnly, field.Default = true, value
		return field
	}
	good := readOnly("good", TypeSelect, "A")
	good.Options = []Option{{ID: "o1", Label: "A"}}
	cells := func(id, value string) Field {
		field := readOnly(id, TypeCells, value)
		field.Places[0].Cells = 3
		return field
	}

	form := testForm(
		placed("radio", "r1", TypeRadio), placed("select", "r1", TypeSelect), placed("multiple", "r1", TypeMultiple),
		placed("cells", "r1", TypeCells), limits,
		good, readOnly("date", TypeDate, SigningDate), readOnly("empty", TypeText, nil),
		readOnly("letters", TypeNumber, "abc"), readOnly("other date", TypeDate, "31.12.2026"),
		cells("fewer", "A1"), cells("full", "A12"), cells("more", "A123"),
	)
	require.Equal(t, []found{
		{ProblemNoOptions, "radio", ""},
		{ProblemNoOptions, "select", ""},
		{ProblemNoOptions, "multiple", ""},
		{ProblemNoCells, "cells", ""},
		{ProblemLimits, "limits", ""},
		{ProblemDefault, "letters", ""},
		{ProblemDefault, "other date", ""},
		{ProblemDefault, "more", ""},
	}, problemsOf(form, nil))
}

// An answer that leaves no trace in the document must not be possible.
func TestCheck_UnplacedOption(t *testing.T) {
	field := func(id, kind string, options ...string) Field {
		f := placed(id, "r1", kind)
		f.Options = []Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}, {ID: "c", Label: "C"}}
		f.Places = nil
		for _, option := range options {
			f.Places = append(f.Places, Place{PageID: "p1", W: 0.1, H: 0.1, OptionID: option})
		}
		return f
	}
	elsewhere := field("elsewhere", TypeRadio, "a", "b", "c")
	elsewhere.Places[2].PageID = "removed"

	form := testForm(
		field("all", TypeRadio, "a", "b", "c"), field("one text", TypeSelect, "a", ""), field("text", TypeMultiple, ""),
		field("radio", TypeRadio, "a", "b"), field("select", TypeSelect, "c"), field("multiple", TypeMultiple, "a", "b", "b"), elsewhere,
		placed("other role", "r2", TypeText),
	)
	require.Equal(t, []found{
		{ProblemUnplaced, "radio", ""},
		{ProblemUnplaced, "select", ""},
		{ProblemUnplaced, "select", ""},
		{ProblemUnplaced, "multiple", ""},
		{ProblemUnplaced, "elsewhere", ""},
	}, problemsOf(form, nil))
}

// One choice must not mark two options.
func TestCheck_RepeatedOption(t *testing.T) {
	field := func(id, kind string, options ...Option) Field {
		f := placed(id, "r1", kind)
		f.Options = options
		return f
	}
	form := testForm(
		field("good", TypeRadio, Option{"a", "A"}, Option{"b", "B"}),
		field("without ids", TypeSelect, Option{"", "A"}, Option{"", "B"}),
		field("label", TypeRadio, Option{"a", "A"}, Option{"b", "A"}),
		field("id", TypeMultiple, Option{"a", "A"}, Option{"a", "B"}),
		placed("other role", "r2", TypeText),
	)
	require.Equal(t, []found{
		{ProblemSameOption, "label", ""},
		{ProblemSameOption, "id", ""},
	}, problemsOf(form, nil))
}

func TestCheck_Ids(t *testing.T) {
	form := testForm(
		placed("", "r1", TypeText), placed("", "r1", TypeText),
		placed("twice", "r1", TypeText), placed("twice", "r2", TypeText),
	)
	form.Roles = append(form.Roles, Role{ID: "r2", Name: "Third"})

	require.Equal(t, []found{
		{ProblemRepeatedRole, "", "r2"},
		{ProblemRepeatedField, "twice", ""},
		{ProblemNoID, "", ""},
		{ProblemNoID, "", ""},
	}, problemsOf(form, nil))
}

func TestCheck_RuleWords(t *testing.T) {
	broken := Rule{Action: "blink", Match: "none", When: []Condition{{FieldID: "a", Op: "matches"}, {FieldID: "a", Op: "like"}}}
	form := testForm(placed("a", "r2", TypeText), placed("b", "r1", TypeText, showIf("a"), broken))

	require.Equal(t, []found{
		{ProblemUnknownAction, "b", ""},
		{ProblemUnknownMatch, "b", ""},
		{ProblemUnknownOp, "b", ""},
		{ProblemUnknownOp, "b", ""},
	}, problemsOf(form, nil))
}

func TestCheck_SigningOrder(t *testing.T) {
	form := testForm(
		placed("a", "r1", TypeText),
		placed("own", "r2", TypeText, showIf("b")),
		placed("b", "r2", TypeText, showIf("a")),
	)
	late := []found{{ProblemAnsweredLater, "b", ""}}

	require.Empty(t, problemsOf(form, map[string]int{"r1": 1, "r2": 2}))
	require.Equal(t, late, problemsOf(form, map[string]int{"r1": 1, "r2": 1}), "at the same time")
	require.Equal(t, late, problemsOf(form, map[string]int{"r1": 2, "r2": 1}), "later")
	require.Equal(t, late, problemsOf(form, map[string]int{"r2": 1}), "a role without a position")
	require.Empty(t, problemsOf(form, nil), "no order, no check of it")
}
