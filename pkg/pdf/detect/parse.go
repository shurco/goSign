package detect

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	maxName    = 100    // characters of a name and of a signer
	maxFormat  = 30     // characters of the format of a date
	maxSide    = 14_400 // points, the longest side of a page
	optionsGap = ";"    // a comma is the decimal sign of many languages
)

// types are those that a tag can ask for. A tag cannot tell how many cells a field has.
var types = []string{
	"text", "number", "signature", "initials", "date", "image", "file",
	"checkbox", "radio", "select", "multiple", "stamp", "phone",
}

// numberFormats are those of the editor.
var numberFormats = []string{"comma", "dot", "space", "usd", "eur", "gbp", "percent"}

// dateFormat is the pattern of a date as the editor writes it: its parts and what stands between them.
var dateFormat = regexp.MustCompile(`^(YYYY|YY|MMMM|MMM|MM|M|DD|D|[^A-Za-z])+$`)

// quotes are the marks that a value can stand in: those of typewriters and those that editors put in their
// place. Any mark of a family closes any other of it.
var quotes = []string{`"“”„«»″＂`, `'‘’‚′`}

func quoteOf(r rune) string {
	for _, family := range quotes {
		if strings.ContainsRune(family, r) {
			return family
		}
	}
	return ""
}

// parse reads what stands between the braces. The code is empty if that is a tag.
func parse(body []rune) (tag Tag, code string) {
	words := scanner{runes: body}
	kind, value, hasValue, ok := words.next()
	tag.Type = strings.ToLower(kind)
	if !ok || hasValue || value != "" || !slices.Contains(types, tag.Type) {
		return Tag{}, ProblemUnknownType
	}
	seen := map[string]bool{}
	for words.more() {
		key, value, hasValue, ok := words.next()
		key = strings.ToLower(key)
		switch {
		case !ok || seen[key]:
			return Tag{}, ProblemInvalidValue
		case key == "optional" && !hasValue:
			tag.Optional = true
		case !hasValue:
			return Tag{}, ProblemUnknownParameter
		default:
			if code := tag.set(key, strings.TrimSpace(value)); code != "" {
				return Tag{}, code
			}
		}
		seen[key] = true
	}
	switch {
	case !tag.takesOptions():
	case len(tag.Options) == 0:
		return Tag{}, ProblemNoOptions
	case tag.Type == "radio" && len(tag.Options) > 1: // every button of a group has its own tag
		return Tag{}, ProblemInvalidValue
	}
	return tag, ""
}

func (t *Tag) takesOptions() bool {
	return t.Type == "radio" || t.Type == "select" || t.Type == "multiple"
}

// set takes one parameter with its value.
func (t *Tag) set(key, value string) (code string) {
	ok := value != ""
	switch key {
	case "name":
		t.Name, ok = value, ok && len([]rune(value)) <= maxName
	case "signer": // a number counts the signers from 1
		n, err := strconv.Atoi(value)
		t.Signer, ok = value, ok && len([]rune(value)) <= maxName && (err != nil || n >= 1)
	case "width":
		t.Width, ok = points(value)
	case "height":
		t.Height, ok = points(value)
	case "options":
		if !t.takesOptions() {
			return ProblemUnknownParameter
		}
		for _, option := range strings.Split(value, optionsGap) {
			if option = strings.TrimSpace(option); option != "" && !slices.Contains(t.Options, option) {
				t.Options = append(t.Options, option)
			}
		}
		ok = len(t.Options) > 0
	case "format":
		switch t.Type {
		case "date":
			t.Format, ok = value, ok && len([]rune(value)) <= maxFormat && dateFormat.MatchString(value)
		case "number":
			t.Format = strings.ToLower(value)
			ok = slices.Contains(numberFormats, t.Format)
		default:
			return ProblemUnknownParameter
		}
	default:
		return ProblemUnknownParameter
	}
	if !ok {
		return ProblemInvalidValue
	}
	return ""
}

// points is a length, at most that of the largest page.
func points(value string) (float64, bool) {
	n, err := strconv.ParseFloat(value, 64)
	return n, err == nil && !math.IsNaN(n) && n >= 1 && n <= maxSide
}

// scanner takes a tag apart into words and key=value pairs.
type scanner struct {
	runes []rune
	at    int
}

func (s *scanner) space() {
	for s.at < len(s.runes) && unicode.IsSpace(s.runes[s.at]) {
		s.at++
	}
}

func (s *scanner) more() bool {
	s.space()
	return s.at < len(s.runes)
}

// until reads up to the first rune that stop accepts.
func (s *scanner) until(stop func(rune) bool) string {
	from := s.at
	for s.at < len(s.runes) && !stop(s.runes[s.at]) {
		s.at++
	}
	return string(s.runes[from:s.at])
}

// next reads a word, with its value if "=" follows. ok is false for a value with a quote that is not closed
// and for a "=" without a word.
func (s *scanner) next() (key, value string, hasValue, ok bool) {
	s.space()
	key = s.until(func(r rune) bool { return unicode.IsSpace(r) || r == '=' })
	s.space()
	if s.at == len(s.runes) || s.runes[s.at] != '=' {
		return key, "", false, key != ""
	}
	s.at++
	s.space()
	if s.at == len(s.runes) {
		return key, "", true, key != ""
	}
	family := quoteOf(s.runes[s.at])
	if family == "" {
		return key, s.until(unicode.IsSpace), true, key != ""
	}
	s.at++
	value = s.until(func(r rune) bool { return strings.ContainsRune(family, r) })
	if s.at == len(s.runes) {
		return key, "", true, false
	}
	s.at++
	return key, value, true, key != ""
}
