package docform

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Limits of the form of a template. MaxPages is also the limit of an upload, see internal/files.
const (
	MaxPages  = 500
	MaxFields = 500
	MaxRoles  = 10
)

// Codes of the problems that only CheckShape finds.
const (
	ProblemVersion       = "unknown_version"
	ProblemTooMany       = "too_many"
	ProblemRepeatedPage  = "repeated_page"
	ProblemUnknownPage   = "unknown_page"
	ProblemUnknownOption = "unknown_option"
	ProblemInvalidPlace  = "invalid_place"
)

// slack lets a place at the edge of a page through after the coordinates were rounded.
const slack = 1e-6

// CheckShape returns what keeps a form from being stored in a template. Unlike Check, it lets through what an
// author has not finished yet: a signer without fields, a choice without options, a field without a place. A
// signature, initials and a stamp are never without a place.
func (f Form) CheckShape() []Problem {
	var problems []Problem
	add := func(code, format string, args ...any) {
		problems = append(problems, Problem{Code: code, Message: fmt.Sprintf(format, args...)})
	}

	if f.Version != Version {
		add(ProblemVersion, "The form has the unknown version %d", f.Version)
	}
	// The other checks take longer with every field, so a form over a limit gets no further.
	for _, list := range []struct {
		name        string
		length, max int
	}{{"pages", len(f.Pages), MaxPages}, {"fields", len(f.Fields), MaxFields}, {"signers", len(f.Roles), MaxRoles}} {
		if list.length > list.max {
			add(ProblemTooMany, "The template has more than %d %s", list.max, list.name)
		}
	}
	if len(problems) > 0 {
		return problems
	}

	roles, pages := map[string]bool{}, map[string]bool{}
	for _, role := range f.Roles {
		switch {
		case role.ID == "":
			add(ProblemNoID, "A signer has no id")
		case roles[role.ID]:
			add(ProblemRepeatedRole, "Two signers have the id %q", role.ID)
		}
		roles[role.ID] = true
	}
	for i, page := range f.Pages {
		switch {
		case page.ID == "" || page.FileID == "":
			add(ProblemNoID, "Page %d has no id or no file", i+1)
		case pages[page.ID]:
			add(ProblemRepeatedPage, "Two pages have the id %q", page.ID)
		}
		pages[page.ID] = true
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
		if field.ID == "" {
			problems = append(problems, field.problem(ProblemNoID, "has no id"))
		}
		if !slices.Contains(types, field.Type) {
			problems = append(problems, field.problem(ProblemUnknownType, "has the unknown type %q", field.Type))
		}
		if !roles[field.RoleID] {
			problems = append(problems, field.problem(ProblemUnknownRole, "belongs to no signer"))
		}
		problems = append(problems, field.checkPlaces(pages)...)
		problems = append(problems, field.checkRegexp()...)
		problems = append(problems, field.checkRuleWords()...)
		problems = append(problems, checkRules(field, fields, deps, nil)...)
	}
	return problems
}

// checkPlaces finds places and options that point at nothing.
func (f Field) checkPlaces(pages map[string]bool) []Problem {
	var problems []Problem
	add := func(code, format string, args ...any) {
		problems = append(problems, f.problem(code, format, args...))
	}

	options := map[string]bool{}
	for _, option := range f.Options {
		if option.ID == "" || options[option.ID] {
			add(ProblemSameOption, "has the option %q without an id of its own", option.Label)
		}
		options[option.ID] = true
	}
	for _, place := range f.Places {
		if !pages[place.PageID] {
			add(ProblemUnknownPage, "has a place on a missing page")
		}
		if place.OptionID != "" && !options[place.OptionID] {
			add(ProblemUnknownOption, "has a place for a missing option")
		}
		inside := place.X >= 0 && place.Y >= 0 && place.W > 0 && place.H > 0 &&
			place.X+place.W <= 1+slack && place.Y+place.H <= 1+slack
		if !inside || place.Cells < 0 {
			add(ProblemInvalidPlace, "has a place outside its page")
		}
	}
	if len(f.Places) == 0 && (f.IsSignature() || f.Type == TypeStamp) {
		add(ProblemNoPlace, "has no place on a page")
	}
	return problems
}

// Tidy removes from the form of a template what a template does not keep there: its name is a column of its
// own, and the time zone is the one of the organization on the day of sending. Coordinates get six digits.
func (f *Form) Tidy() {
	f.Title, f.Timezone = "", ""
	round := func(part float64) float64 { return math.Round(part*1e6) / 1e6 }
	for _, field := range f.Fields {
		for i := range field.Places {
			place := &field.Places[i]
			place.X, place.Y, place.W, place.H = round(place.X), round(place.Y), round(place.W), round(place.H)
		}
	}
}

// SetPages replaces the pages of the form. The places on a page that is gone go too. So does a field that had
// places and has none left, with the conditions about it.
func (f *Form) SetPages(pages []Page) {
	f.Pages = pages
	kept := map[string]bool{}
	for _, page := range pages {
		kept[page.ID] = true
	}

	gone := map[string]bool{}
	f.Fields = slices.DeleteFunc(f.Fields, func(field Field) bool {
		lost := len(field.Places) > 0 && !slices.ContainsFunc(field.Places, func(place Place) bool { return kept[place.PageID] })
		if lost {
			gone[field.ID] = true
		}
		return lost
	})
	for i := range f.Fields {
		field := &f.Fields[i]
		field.Places = slices.DeleteFunc(field.Places, func(place Place) bool { return !kept[place.PageID] })
		field.Rules = slices.DeleteFunc(field.Rules, func(rule Rule) bool {
			return len(rule.When) > 0 && !slices.ContainsFunc(rule.When, func(c Condition) bool { return !gone[c.FieldID] })
		})
		for j := range field.Rules {
			field.Rules[j].When = slices.DeleteFunc(field.Rules[j].When, func(c Condition) bool { return gone[c.FieldID] })
		}
	}
}

// ByField gives the texts of the problems by the id of the field. Those of the form as a whole are under "".
func ByField(problems []Problem) map[string]string {
	texts := map[string][]string{}
	for _, problem := range problems {
		texts[problem.FieldID] = append(texts[problem.FieldID], problem.Message)
	}
	fields := make(map[string]string, len(texts))
	for id, list := range texts {
		fields[id] = strings.Join(list, "; ")
	}
	return fields
}
