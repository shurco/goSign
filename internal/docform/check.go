package docform

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
)

// Codes of problems.
const (
	ProblemUnknownType   = "unknown_type"
	ProblemNoID          = "field_without_id"
	ProblemRepeatedField = "repeated_field"
	ProblemRepeatedRole  = "repeated_role"
	ProblemUnknownAction = "unknown_action"
	ProblemUnknownMatch  = "unknown_match"
	ProblemUnknownOp     = "unknown_operator"
	ProblemUnknownRole   = "unknown_role"
	ProblemRoleNoFields  = "role_without_fields"
	ProblemNoPlace       = "field_without_place"
	ProblemUnknownField  = "unknown_field"
	ProblemCycle         = "rule_cycle"
	ProblemPattern       = "invalid_pattern"
	ProblemAnsweredLater = "answered_later"
	ProblemNoOptions     = "field_without_options"
	ProblemUnplaced      = "option_without_place"
	ProblemSameOption    = "repeated_option"
	ProblemNoCells       = "field_without_cells"
	ProblemLimits        = "invalid_limits"
	ProblemDefault       = "invalid_default"
)

// Problem is one reason why the form cannot be sent. It has the id of a field or of a role.
type Problem struct {
	Code    string `json:"code"`
	FieldID string `json:"field_id,omitempty"`
	RoleID  string `json:"role_id,omitempty"`
	Message string `json:"message"`
}

var (
	types = []string{
		TypeText, TypeNumber, TypeSignature, TypeInitials, TypeDate, TypeImage, TypeFile,
		TypeCheckbox, TypeRadio, TypeSelect, TypeMultiple, TypeCells, TypeStamp, TypePhone,
	}
	actions   = []string{ActionShow, ActionHide, ActionRequire, ActionDisable}
	matches   = []string{MatchAll, MatchAny}
	operators = []string{
		OpEquals, OpNotEquals, OpContains, OpNotContains, OpGreaterThan, OpLessThan, OpIsEmpty, OpIsNotEmpty,
	}
)

// Check returns everything that keeps the form from being sent. Positions is the signing
// order by role id: 1, 2, 3 one after another, 1, 1, 1 at the same time. Without it the
// order of the answers is not checked.
func (f Form) Check(positions map[string]int) []Problem {
	var problems []Problem
	roles := map[string]bool{}
	for _, role := range f.Roles {
		if roles[role.ID] {
			problems = append(problems, Problem{
				Code: ProblemRepeatedRole, RoleID: role.ID,
				Message: fmt.Sprintf("Signer %q repeats the id of another signer", cmp.Or(role.Name, role.ID)),
			})
			continue
		}
		roles[role.ID] = true
		if !slices.ContainsFunc(f.Fields, func(field Field) bool { return field.RoleID == role.ID }) {
			problems = append(problems, Problem{
				Code: ProblemRoleNoFields, RoleID: role.ID,
				Message: fmt.Sprintf("Signer %q has no fields", cmp.Or(role.Name, role.ID)),
			})
		}
	}

	fields := make(map[string]Field, len(f.Fields))
	for _, field := range f.Fields {
		if _, repeated := fields[field.ID]; repeated && field.ID != "" {
			problems = append(problems, field.problem(ProblemRepeatedField, "repeats the id of another field"))
		}
		fields[field.ID] = field
	}
	deps := dependencies(fields)
	for _, field := range f.Fields {
		problems = append(problems, f.checkField(field)...)
		problems = append(problems, field.checkRuleWords()...)
		problems = append(problems, checkRules(field, fields, deps, positions)...)
	}
	return problems
}

func (f Form) checkField(field Field) []Problem {
	var problems []Problem
	if field.ID == "" {
		problems = append(problems, field.problem(ProblemNoID, "has no id"))
	}
	if !slices.Contains(types, field.Type) {
		problems = append(problems, field.problem(ProblemUnknownType, "has the unknown type %q", field.Type))
	}
	if !slices.ContainsFunc(f.Roles, func(role Role) bool { return role.ID == field.RoleID }) {
		problems = append(problems, field.problem(ProblemUnknownRole, "belongs to no signer"))
	}
	// The editor adds a file field without a place: the file is not printed on a page.
	if field.Type != TypeFile && !slices.ContainsFunc(field.Places, f.hasPage) {
		problems = append(problems, field.problem(ProblemNoPlace, "has no place on a page"))
	}
	for _, option := range f.unplacedOptions(field) {
		problems = append(problems, field.problem(ProblemUnplaced, "has no place for the option %q", option.Label))
	}
	problems = append(problems, field.checkRegexp()...)
	return append(problems, field.checkContent()...)
}

func (f Field) checkRegexp() []Problem {
	if _, err := regexp.Compile(f.Check.Pattern); err != nil {
		return []Problem{f.problem(ProblemPattern, "has a pattern the server cannot use: %v", err)}
	}
	return nil
}

// checkContent finds what would leave the signer without a right answer.
func (f Field) checkContent() []Problem {
	var problems []Problem
	switch f.Type {
	case TypeRadio, TypeSelect, TypeMultiple:
		if len(f.Options) == 0 {
			problems = append(problems, f.problem(ProblemNoOptions, "has nothing to choose from"))
		}
		// The answer is a label, and a mark on the page has an id: one choice would mark both options.
		ids, labels := map[string]bool{}, map[string]bool{}
		for _, option := range f.Options {
			if labels[option.Label] || option.ID != "" && ids[option.ID] {
				problems = append(problems, f.problem(ProblemSameOption, "has the option %q twice", option.Label))
			}
			ids[option.ID], labels[option.Label] = true, true
		}
	case TypeCells:
		if slices.ContainsFunc(f.Places, func(place Place) bool { return place.Cells < 1 }) {
			problems = append(problems, f.problem(ProblemNoCells, "has no cells"))
		}
	}
	if f.Check.Min != nil && f.Check.Max != nil && *f.Check.Min > *f.Check.Max {
		problems = append(problems, f.problem(ProblemLimits, "has a minimum over its maximum"))
	}
	// Validate takes a value of the author as it is: the signer cannot correct it.
	if f.ReadOnly && f.Default != SigningDate {
		budget := int64(maxAllPixels)
		if message := f.checkAnswer(f.Default, false, &budget); message != "" {
			problems = append(problems, f.problem(ProblemDefault, "is read-only, and its value is wrong: %s", message))
		}
	}
	return problems
}

func (f Form) hasPage(place Place) bool {
	return slices.ContainsFunc(f.Pages, func(page Page) bool { return page.ID == place.PageID })
}

// unplacedOptions returns the options that would leave no trace in the document: the field prints only marks, and
// none of them is for the option.
func (f Form) unplacedOptions(field Field) []Option {
	switch field.Type {
	case TypeRadio, TypeSelect, TypeMultiple:
	default:
		return nil
	}
	marked := map[string]bool{}
	for _, place := range field.Places {
		if !f.hasPage(place) {
			continue
		}
		if place.OptionID == "" {
			return nil // the answer is printed here as a text
		}
		marked[place.OptionID] = true
	}
	if len(marked) == 0 {
		return nil // no place at all is a problem of its own
	}
	return slices.DeleteFunc(slices.Clone(field.Options), func(option Option) bool { return marked[option.ID] })
}

// checkRuleWords finds words that mean nothing to States, which would ignore them.
func (f Field) checkRuleWords() []Problem {
	var problems []Problem
	for _, rule := range f.Rules {
		if !slices.Contains(actions, rule.Action) {
			problems = append(problems, f.problem(ProblemUnknownAction, "has a rule with the unknown action %q", rule.Action))
		}
		if !slices.Contains(matches, rule.Match) {
			problems = append(problems, f.problem(ProblemUnknownMatch, "has a rule with the unknown match %q", rule.Match))
		}
		for _, condition := range rule.When {
			if !slices.Contains(operators, condition.Op) {
				problems = append(problems, f.problem(ProblemUnknownOp, "has a rule with the unknown operator %q", condition.Op))
			}
		}
	}
	return problems
}

func checkRules(field Field, fields map[string]Field, deps map[string][]string, positions map[string]int) []Problem {
	var problems []Problem
	for _, id := range field.dependsOn() {
		source, ok := fields[id]
		if !ok {
			problems = append(problems, field.problem(ProblemUnknownField, "has a rule about a missing field %q", id))
			continue
		}
		if positions == nil || source.RoleID == field.RoleID {
			continue
		}
		if position, ok := positions[source.RoleID]; !ok || position >= positions[field.RoleID] {
			problems = append(problems, field.problem(ProblemAnsweredLater,
				"has a rule about %q, which is not answered before it", source.title()))
		}
	}
	if reaches(deps, field.dependsOn(), field.ID, map[string]bool{}) {
		problems = append(problems, field.problem(ProblemCycle, "depends on itself through its rules"))
	}
	return problems
}

// dependsOn returns the ids of the fields in the rules, each once.
func (f Field) dependsOn() []string {
	var ids []string
	seen := map[string]bool{} // a request can have any number of conditions
	for _, rule := range f.Rules {
		for _, condition := range rule.When {
			if !seen[condition.FieldID] {
				seen[condition.FieldID] = true
				ids = append(ids, condition.FieldID)
			}
		}
	}
	return ids
}

// dependencies are dependsOn of every field by its id. They are found once: reaches asks for them again and again.
func dependencies(fields map[string]Field) map[string][]string {
	deps := make(map[string][]string, len(fields))
	for id, field := range fields {
		deps[id] = field.dependsOn()
	}
	return deps
}

// reaches reports whether the rules lead from the ids to the target.
func reaches(deps map[string][]string, from []string, target string, seen map[string]bool) bool {
	for _, id := range from {
		if id == target {
			return true
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if reaches(deps, deps[id], target, seen) {
			return true
		}
	}
	return false
}

func (f Field) title() string { return cmp.Or(f.Name, f.ID) }

func (f Field) problem(code, format string, args ...any) Problem {
	return Problem{Code: code, FieldID: f.ID, Message: fmt.Sprintf("Field %q ", f.title()) + fmt.Sprintf(format, args...)}
}
