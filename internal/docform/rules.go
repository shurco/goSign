package docform

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The rules are evaluated as in the browser, see useConditions.svelte.ts: the values keep
// the JavaScript meaning of ===, String() and Number(). fixtures/conditions.json runs on
// both sides and holds them together.

// State is what the rules make of a field.
type State struct{ Visible, Required, Disabled bool }

// States evaluates the rules of every field. The values are answers by field id, of the
// types that encoding/json decodes into any. The answer of a hidden field still counts.
func States(f Form, values map[string]any) map[string]State {
	states := make(map[string]State, len(f.Fields))
	for _, field := range f.Fields {
		states[field.ID] = stateOf(field, values)
	}
	return states
}

func stateOf(field Field, values map[string]any) State {
	state := State{Visible: true, Required: field.Required}
	for _, rule := range field.Rules {
		met := rule.holds(values)
		switch rule.Action {
		case ActionShow:
			state.Visible = met
		case ActionHide:
			state.Visible = state.Visible && !met
		case ActionRequire:
			state.Required = state.Required || met
		case ActionDisable:
			state.Disabled = state.Disabled || met
		}
	}
	return state
}

func (r Rule) holds(values map[string]any) bool {
	met := func(c Condition) bool { return c.holds(values[c.FieldID]) }
	if r.Match == MatchAll {
		return !slices.ContainsFunc(r.When, func(c Condition) bool { return !met(c) })
	}
	return slices.ContainsFunc(r.When, met)
}

func (c Condition) holds(value any) bool {
	if value == nil {
		switch c.Op {
		case OpIsEmpty:
			return true
		case OpEquals:
			return c.Value == ""
		case OpNotEquals:
			return c.Value != ""
		}
		return false // not_contains too
	}

	switch c.Op {
	case OpEquals:
		return sameValue(value, c.Value)
	case OpNotEquals:
		return !sameValue(value, c.Value)
	case OpContains:
		return strings.Contains(textOf(value), textOf(c.Value))
	case OpNotContains:
		return !strings.Contains(textOf(value), textOf(c.Value))
	case OpGreaterThan:
		return numberOf(value) > numberOf(c.Value)
	case OpLessThan:
		return numberOf(value) < numberOf(c.Value)
	case OpIsEmpty:
		return isEmpty(value)
	case OpIsNotEmpty:
		return !isEmpty(value)
	}
	return false
}

// sameValue is ===. Two lists are never the same, and Go panics when it compares them.
func sameValue(a, b any) bool {
	switch a.(type) {
	case string, float64, bool:
		return a == b
	}
	return false
}

func isEmpty(value any) bool {
	return value == nil || value == "" || value == false || value == 0.0 || isEmptyList(value)
}

func isEmptyList(value any) bool {
	list, ok := value.([]any)
	return ok && len(list) == 0
}

// textOf is String().
func textOf(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			if item != nil {
				parts[i] = textOf(item)
			}
		}
		return strings.Join(parts, ",")
	case map[string]any:
		return "[object Object]"
	}
	// encoding/json writes numbers, true, false and null as JavaScript does.
	text, _ := json.Marshal(value)
	return string(text)
}

var decimal = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// numberOf is Number(): NaN for what is not a number.
// ponytail: 0x10 and Infinity as text are NaN here, no input of the signing page gives them.
func numberOf(value any) float64 {
	switch v := value.(type) {
	case nil:
		return 0
	case float64:
		return v
	case bool:
		if v {
			return 1
		}
		return 0
	case string, []any:
		text := strings.TrimSpace(textOf(v))
		if text == "" {
			return 0
		}
		if decimal.MatchString(text) {
			number, _ := strconv.ParseFloat(text, 64) // out of range gives an infinity, as in the browser
			return number
		}
	}
	return math.NaN()
}
