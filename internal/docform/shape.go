package docform

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// Limits of the form of a template. MaxPages is also the limit of an upload, see internal/files.
const (
	MaxPages  = 500
	MaxFields = 500
	MaxRoles  = 10
)

// Limits of one field of a template.
const (
	maxName       = 100      // characters
	maxExternal   = 500      // characters of an external name
	maxPlaces     = MaxPages // initials on every page
	maxOptions    = 500
	maxRules      = 20
	maxConditions = 100 // of all the rules
	maxCells      = 40
)

// Codes of the problems that only CheckShape finds.
const (
	ProblemVersion       = "unknown_version"
	ProblemTooMany       = "too_many"
	ProblemRepeatedPage  = "repeated_page"
	ProblemUnknownPage   = "unknown_page"
	ProblemUnknownOption = "unknown_option"
	ProblemInvalidPlace  = "invalid_place"
	ProblemLongName      = "name_too_long"
)

// slack lets a place at the edge of a page through after the coordinates were rounded.
const slack = 1.5e-6 // x and w rounded to six digits each, and the error of their sum

// CheckShape returns what keeps a form from being stored in a template. Unlike Check, it lets through what an
// author has not finished yet: a signer without fields, a choice without options, a field without a place. A
// signature, initials and a stamp are never without a place. A very wrong form gets only the first maxProblems.
func (f Form) CheckShape() []Problem {
	var problems problemList
	add := func(code, format string, args ...any) {
		problems.add(Problem{Code: code, Message: fmt.Sprintf(format, short(args)...)})
	}

	if f.Version != Version {
		add(ProblemVersion, "The form has the unknown version %d", f.Version)
	}
	// The other checks take longer with every field, so a form over a limit gets no further.
	f.checkLimits(&problems)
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

	f.checkFields(nil, &problems, func(field Field) {
		field.checkPlaces(pages, &problems)
		field.checkRegexp(&problems)
		field.checkDefault(&problems)
	})
	return problems
}

// CheckLimits returns what makes a form too large to work with. It holds for every form: that of a template
// and that of a document itself.
func (f Form) CheckLimits() []Problem {
	var problems problemList
	f.checkLimits(&problems)
	return problems
}

func (f Form) checkLimits(problems *problemList) {
	for _, list := range []struct {
		name        string
		length, max int
	}{{"pages", len(f.Pages), MaxPages}, {"fields", len(f.Fields), MaxFields}, {"signers", len(f.Roles), MaxRoles}} {
		if list.length > list.max {
			message := fmt.Sprintf("The form has more than %d %s", list.max, list.name)
			problems.add(Problem{Code: ProblemTooMany, Message: message})
		}
	}
	// A form with too many fields is not read field by field.
	if len(*problems) > 0 {
		return
	}
	for _, field := range f.Fields {
		field.checkSize(problems)
	}
}

// CutName cuts a name that comes from elsewhere to what a field can have.
func CutName(name string) string { return cutAt(name, maxName) }

// CutExternalName is CutName for the external name.
func CutExternalName(name string) string { return cutAt(name, maxExternal) }

func cutAt(s string, limit int) string {
	for i := range s {
		if limit == 0 {
			return s[:i]
		}
		limit--
	}
	return s
}

// checkSize finds what is too long in a field. The other checks take longer the more it has.
func (f Field) checkSize(problems *problemList) {
	if utf8.RuneCountInString(f.Name) > maxName {
		problems.add(f.problem(ProblemLongName, "has a name of more than %d characters", maxName))
	}
	if utf8.RuneCountInString(f.ExternalName) > maxExternal {
		problems.add(f.problem(ProblemLongName, "has an external name of more than %d characters", maxExternal))
	}
	conditions := 0
	for _, rule := range f.Rules {
		conditions += len(rule.When)
	}
	for _, list := range []struct {
		name        string
		length, max int
	}{
		{"places", len(f.Places), maxPlaces},
		{"options", len(f.Options), maxOptions},
		{"rules", len(f.Rules), maxRules},
		{"conditions", conditions, maxConditions},
	} {
		if list.length > list.max {
			problems.add(f.problem(ProblemTooMany, "has more than %d %s", list.max, list.name))
		}
	}
	if slices.ContainsFunc(f.Places, func(place Place) bool { return place.Cells < 0 || place.Cells > maxCells }) {
		problems.add(f.problem(ProblemInvalidPlace, "has a place with more than %d cells, or less than none", maxCells))
	}
}

// checkDefault finds a value of the author of another kind than the field holds. The signing page starts
// with it as it is.
func (f Field) checkDefault(problems *problemList) {
	var fits bool
	switch value := f.Default.(type) {
	case nil:
		fits = true
	case bool:
		fits = f.Type == TypeCheckbox
	case string:
		fits = f.Type != TypeCheckbox && f.Type != TypeMultiple
	case float64:
		fits = f.Type == TypeNumber
	case []any:
		isText := func(item any) bool { _, ok := item.(string); return ok }
		fits = f.Type == TypeMultiple && !slices.ContainsFunc(value, func(item any) bool { return !isText(item) })
	}
	if !fits {
		problems.add(f.problem(ProblemDefault, "has a value that such a field cannot hold"))
	}
}

// checkPlaces finds places and options that point at nothing.
func (f Field) checkPlaces(pages map[string]bool, problems *problemList) {
	add := func(code, format string, args ...any) {
		problems.add(f.problem(code, format, args...))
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
		if !inside {
			add(ProblemInvalidPlace, "has a place outside its page")
		}
	}
	if len(f.Places) == 0 && (f.IsSignature() || f.Type == TypeStamp) {
		add(ProblemNoPlace, "has no place on a page")
	}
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
