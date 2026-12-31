package docform

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// The rules are evaluated as in the browser, see web/private/src/lib/editor/rules.ts: the values keep
// the JavaScript meaning of ===, String() and Number(). fixtures/conditions.json runs on
// both sides and holds them together.

// State is what the rules make of a field.
type State struct{ Visible, Required, Disabled bool }

// States evaluates the rules of every field. The values are answers by field id, of the
// types that encoding/json decodes into any. A hidden or disabled field has no answer for
// the rules of other fields, whatever its value is.
func States(f Form, values map[string]any) map[string]State {
	e := evaluation{fields: map[string]Field{}, values: values, states: map[string]State{}}
	for _, field := range f.Fields {
		e.fields[field.ID] = field
	}
	for _, field := range f.Fields {
		e.visit(field)
	}
	return e.states
}

type evaluation struct {
	fields map[string]Field
	values map[string]any
	states map[string]State
}

// visit finds the state of the field after the states of the fields in its rules.
func (e evaluation) visit(field Field) {
	if _, visited := e.states[field.ID]; visited {
		return
	}
	// Ends a cycle, which Check does not let through.
	e.states[field.ID] = State{Visible: true, Required: field.Required}
	for _, id := range field.dependsOn() {
		if source, ok := e.fields[id]; ok {
			e.visit(source)
		}
	}
	e.states[field.ID] = e.stateOf(field)
}

func (e evaluation) answerOf(id string) any {
	if state, ok := e.states[id]; ok && (!state.Visible || state.Disabled) {
		return nil
	}
	if text, ok := e.values[id].(string); ok && trim(text) == "" {
		return ""
	}
	if file, ok := AttachmentOf(e.values[id]); ok { // a rule about a file looks at its name
		return file.Name
	}
	return e.values[id]
}

func (e evaluation) stateOf(field Field) State {
	state := State{Visible: true, Required: field.Required}
	for _, rule := range field.Rules {
		met := rule.holds(e.answerOf)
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

func (r Rule) holds(answerOf func(id string) any) bool {
	met := func(c Condition) bool { return c.holds(answerOf(c.FieldID)) }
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
		return greater(value, c.Value)
	case OpLessThan:
		return greater(c.Value, value)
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

// dayShape is a date as a date input and a condition hold it. Such texts sort as the days do.
var dayShape = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// greater compares two dates as days and everything else as numbers.
func greater(a, b any) bool {
	first, isText := a.(string)
	second, alsoText := b.(string)
	if isText && alsoText && dayShape.MatchString(first) && dayShape.MatchString(second) {
		return first > second
	}
	return numberOf(a) > numberOf(b)
}

func isEmpty(value any) bool {
	return value == nil || value == "" || value == false || value == 0.0 || isEmptyList(value)
}

func isEmptyList(value any) bool {
	list, ok := value.([]any)
	return ok && len(list) == 0
}

// trim is trim() of JavaScript, which knows one more space than Go and one less.
func trim(text string) string {
	return strings.TrimFunc(text, func(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) })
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
// ponytail: 0x10 and Infinity as text are NaN here, no input of the signing page gives them. Read
// them too when rules can compare what other inputs or clients send.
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
		text := trim(textOf(v))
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
