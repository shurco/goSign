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
	ProblemUnknownMethod = "unknown_method"
)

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
	methods = []string{MethodDrawn, MethodTyped, MethodUpload}
)

// Check returns everything that keeps the form from being sent. Positions is the signing
// order by role id: 1, 2, 3 one after another, 1, 1, 1 at the same time. Without it the
// order of the answers is not checked. A very wrong form gets only the first maxProblems.
func (f Form) Check(positions map[string]int) []Problem {
	var problems problemList
	roles := map[string]bool{}
	for _, role := range f.Roles {
		if roles[role.ID] {
			problems.add(Problem{
				Code: ProblemRepeatedRole, RoleID: role.ID,
				Message: fmt.Sprintf("Signer %q repeats the id of another signer", cut(cmp.Or(role.Name, role.ID))),
			})
			continue
		}
		roles[role.ID] = true
		if !slices.ContainsFunc(f.Fields, func(field Field) bool { return field.RoleID == role.ID }) {
			problems.add(Problem{
				Code: ProblemRoleNoFields, RoleID: role.ID,
				Message: fmt.Sprintf("Signer %q has no fields", cut(cmp.Or(role.Name, role.ID))),
			})
		}
	}

	f.checkFields(positions, &problems, func(field Field) { f.checkToSend(field, &problems) })
	return problems
}

// checkFields finds what is wrong with the fields of any form, one that is stored and one that is sent. Own
// adds to it for each field what only one of them asks.
func (f Form) checkFields(positions map[string]int, problems *problemList, own func(Field)) {
	fields := make(map[string]Field, len(f.Fields))
	for _, field := range f.Fields {
		if _, repeated := fields[field.ID]; repeated && field.ID != "" {
			problems.add(field.problem(ProblemRepeatedField, "repeats the id of another field"))
		}
		fields[field.ID] = field
	}
	deps := dependencies(fields)
	for _, field := range f.Fields {
		if field.ID == "" {
			problems.add(field.problem(ProblemNoID, "has no id"))
		}
		if !slices.Contains(types, field.Type) {
			problems.add(field.problem(ProblemUnknownType, "has the unknown type %q", field.Type))
		}
		if !slices.ContainsFunc(f.Roles, func(role Role) bool { return role.ID == field.RoleID }) {
			problems.add(field.problem(ProblemUnknownRole, "belongs to no signer"))
		}
		own(field)
		field.checkWords(problems)
		checkRules(field, fields, deps, positions, problems)
	}
}

func (f Form) checkToSend(field Field, problems *problemList) {
	// The editor adds a file field without a place: the file is not printed on a page.
	if field.Type != TypeFile && !slices.ContainsFunc(field.Places, f.hasPage) {
		problems.add(field.problem(ProblemNoPlace, "has no place on a page"))
	}
	for _, option := range f.unplacedOptions(field) {
		problems.add(field.problem(ProblemUnplaced, "has no place for the option %q", option.Label))
	}
	field.checkRegexp(problems)
	field.checkContent(problems)
}

func (f Field) checkRegexp(problems *problemList) {
	if _, err := regexp.Compile(f.Check.Pattern); err != nil {
		problems.add(f.problem(ProblemPattern, "has a pattern the server cannot use: %v", err))
	}
}

// checkContent finds what would leave the signer without a right answer.
func (f Field) checkContent(problems *problemList) {
	switch f.Type {
	case TypeRadio, TypeSelect, TypeMultiple:
		if len(f.Options) == 0 {
			problems.add(f.problem(ProblemNoOptions, "has nothing to choose from"))
		}
		// The answer is a label, and a mark on the page has an id: one choice would mark both options.
		ids, labels := map[string]bool{}, map[string]bool{}
		for _, option := range f.Options {
			if trim(option.Label) == "" { // an empty answer is no answer
				problems.add(f.problem(ProblemNoOptions, "has an option without a text"))
			}
			if labels[option.Label] || option.ID != "" && ids[option.ID] {
				problems.add(f.problem(ProblemSameOption, "has the option %q twice", option.Label))
			}
			ids[option.ID], labels[option.Label] = true, true
		}
	case TypeCells:
		if slices.ContainsFunc(f.Places, func(place Place) bool { return place.Cells < 1 }) {
			problems.add(f.problem(ProblemNoCells, "has no cells"))
		}
	}
	if f.Check.Min != nil && f.Check.Max != nil && *f.Check.Min > *f.Check.Max {
		problems.add(f.problem(ProblemLimits, "has a minimum over its maximum"))
	}
	// Validate takes a value of the author as it is: the signer cannot correct it.
	if f.ReadOnly && f.Default != SigningDate {
		budget := int64(maxAllPixels)
		if message := f.checkAnswer(f.Default, false, &budget); message != "" {
			problems.add(f.problem(ProblemDefault, "is read-only, and its value is wrong: %s", message))
		}
	}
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

// checkWords finds words that the server does not know. States would ignore those of a rule, and an old
// page would allow every way to sign.
func (f Field) checkWords(problems *problemList) {
	for _, method := range f.Look.Methods {
		if !slices.Contains(methods, method) {
			problems.add(f.problem(ProblemUnknownMethod, "has the unknown way to sign %q", method))
		}
	}
	for _, rule := range f.Rules {
		if !slices.Contains(actions, rule.Action) {
			problems.add(f.problem(ProblemUnknownAction, "has a rule with the unknown action %q", rule.Action))
		}
		if !slices.Contains(matches, rule.Match) {
			problems.add(f.problem(ProblemUnknownMatch, "has a rule with the unknown match %q", rule.Match))
		}
		for _, condition := range rule.When {
			if !slices.Contains(operators, condition.Op) {
				problems.add(f.problem(ProblemUnknownOp, "has a rule with the unknown operator %q", condition.Op))
			}
		}
	}
}

func checkRules(field Field, fields map[string]Field, deps map[string][]string, positions map[string]int, problems *problemList) {
	for _, id := range field.dependsOn() {
		source, ok := fields[id]
		if !ok {
			problems.add(field.problem(ProblemUnknownField, "has a rule about a missing field %q", id))
			continue
		}
		if positions == nil || source.RoleID == field.RoleID {
			continue
		}
		if position, ok := positions[source.RoleID]; !ok || position >= positions[field.RoleID] {
			problems.add(field.problem(ProblemAnsweredLater,
				"has a rule about %q, which is not answered before it", source.title()))
		}
	}
	if reaches(deps, field.dependsOn(), field.ID, map[string]bool{}) {
		problems.add(field.problem(ProblemCycle, "depends on itself through its rules"))
	}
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
