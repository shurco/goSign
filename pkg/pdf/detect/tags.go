// Package detect finds the places of fields in what a PDF page shows.
//
// This file reads the tags in the text of a document, see docs/TEXT_TAGS.md:
//
//	{{type parameter=value ...}}
//
// The text is not trusted: every length is limited, and the search of a line takes time in proportion to
// its length.
package detect

import (
	"slices"
	"strings"
	"unicode"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/text"
)

// Codes of the problems of tags. The last five are for the caller, which knows what has room for a field.
const (
	ProblemBroken           = "broken_tag" // {{ without }} on its line
	ProblemUnknownType      = "unknown_type"
	ProblemUnknownParameter = "unknown_parameter" // or one that the type does not take
	ProblemInvalidValue     = "invalid_value"     // also a parameter that is there twice
	ProblemNoOptions        = "missing_options"
	ProblemTooManyFields    = "too_many_fields"
	ProblemTooManySigners   = "too_many_signers"
	ProblemUnknownSigner    = "unknown_signer"
	ProblemOutsidePage      = "outside_page"
	ProblemTooMuchText      = "too_much_text" // the tags of the page are not read
	ProblemTilted           = "tilted_tag"    // slanted or upright text
)

const (
	// maxTag is how many characters a tag has at most, with its braces.
	maxTag = 500
	// maxText is how many characters of a wrong tag its problem quotes.
	maxText = 200
	// wordGap is how many times wider than between two letters the gap of a space is at least, if letters
	// stand apart: two spacings and the space, against one spacing. Between two letters stands the median gap:
	// a pair such as "fi" can be much closer.
	wordGap = 1.5
)

// Tag is a field that the text of a document asks for.
type Tag struct {
	Page     int // from 0
	From, To int // its characters among those of the page, braces included
	Area     engine.Box
	Text     string // as it is in the document

	Type          string
	Name          string
	Signer        string // a name or a number, empty for the first signer
	Width, Height float64
	Optional      bool
	Options       []string
	Format        string // of a date or a number
}

// Problem is a tag that could not be read. It stays in the text.
type Problem struct {
	Code string
	Page int // from 0
	Area engine.Box
	Text string
}

// Tags reads the tags of the lines.
func Tags(lines []text.Line) (tags []Tag, problems []Problem) {
	for _, line := range lines {
		s := readable(line)
		// The next }} is kept until an opening has passed it: a line of {{ would else be searched to its end
		// again for each of them.
		closing := 0
		for at := 0; ; {
			open := s.find('{', at)
			if open < 0 {
				break
			}
			if closing >= 0 && closing < open+2 {
				closing = s.find('}', open+2)
			}
			// A tag has no braces of another one inside.
			if next := s.find('{', open+2); next >= 0 && (closing < 0 || next < closing) {
				problems = append(problems, s.problem(ProblemBroken, open, next))
				at = next
				continue
			}
			if closing < 0 || closing+2-open > maxTag {
				end := min(len(s.runes), open+maxTag)
				problems = append(problems, s.problem(ProblemBroken, open, end))
				at = end
				continue
			}
			at = closing + 2
			tag, code := parse(s.runes[open+2 : closing])
			if code != "" && slices.Contains(s.generated[open+2:closing], true) {
				// Spaces that PDFium has put between letters that stand apart are not a part of the tag.
				if joined, second := parse(s.typed(open+2, closing)); second == "" {
					tag, code = joined, ""
				}
			}
			if code != "" {
				problems = append(problems, s.problem(code, open, at))
				continue
			}
			found := s.problem("", open, at)
			if tilted(line.Chars[s.index[open]:s.index[at-1]+1], found.Area) {
				problems = append(problems, s.problem(ProblemTilted, open, at))
				continue
			}
			tag.Page, tag.Area, tag.Text = line.Page, found.Area, found.Text
			tag.From, tag.To = line.First+s.index[open], line.First+s.index[at-1]+1
			tags = append(tags, tag)
		}
	}
	return tags, problems
}

// tilted tells that the characters do not stand side by side: their box is much higher than the highest of
// them. A field or a white rectangle over that box would cover what has nothing to do with the tag.
func tilted(chars []engine.Char, area engine.Box) bool {
	highest := 0.0
	for _, c := range chars {
		highest = max(highest, c.Box.H)
	}
	return area.H > 2*highest
}

// letters are the characters of a line that a tag can have.
type letters struct {
	line      text.Line
	runes     []rune
	index     []int // of each rune among the characters of the line
	generated []bool
}

// ignored are characters that nobody sees: PDFium marks a hyphen at the end of a line with U+0002, and
// editors leave soft hyphens and spaces of no width.
func ignored(r rune) bool {
	return r == '\u00ad' || r == '\ufeff' || r >= '\u200b' && r <= '\u200d' || unicode.IsControl(r) && !unicode.IsSpace(r)
}

func readable(line text.Line) letters {
	s := letters{line: line}
	brace := func(r rune) bool { return r == '{' || r == '}' }
	for i, c := range line.Chars {
		if ignored(c.Rune) {
			continue
		}
		// Between two braces that stand apart PDFium puts a space.
		if c.Generated && unicode.IsSpace(c.Rune) && len(s.runes) > 0 && i+1 < len(line.Chars) &&
			brace(s.runes[len(s.runes)-1]) && line.Chars[i+1].Rune == s.runes[len(s.runes)-1] {
			continue
		}
		s.runes = append(s.runes, c.Rune)
		s.index = append(s.index, i)
		s.generated = append(s.generated, c.Generated)
	}
	return s
}

// find is the place of the next two of the brace from at, -1 for none.
func (s letters) find(brace rune, at int) int {
	for i := at; i+1 < len(s.runes); i++ {
		if s.runes[i] == brace && s.runes[i+1] == brace {
			return i
		}
	}
	return -1
}

// typed are the runes from..to, which stand between two others, without the spaces that PDFium has put between
// letters that stand apart. A space of the file between such letters is lost among them: it shows as a gap far
// wider than the others.
func (s letters) typed(from, to int) []rune {
	gaps := make([]float64, to-from)
	var all []float64
	for i := from; i < to; i++ {
		if !s.generated[i] {
			continue
		}
		before, after := s.line.Chars[s.index[i-1]].Box, s.line.Chars[s.index[i+1]].Box
		// The distance along the direction of the line, whichever that is; along the other one it is below zero.
		gaps[i-from] = max(after.X-before.X-before.W, before.X-after.X-after.W,
			after.Y-before.Y-before.H, before.Y-after.Y-after.H)
		all = append(all, gaps[i-from])
	}
	slices.Sort(all)
	var usual float64
	if len(all) > 0 {
		usual = all[(len(all)-1)/2]
	}
	var runes []rune
	for i := from; i < to; i++ {
		if !s.generated[i] || usual > 0 && gaps[i-from] > wordGap*usual {
			runes = append(runes, s.runes[i])
		}
	}
	return runes
}

// problem quotes the runes from..to and takes the place of their characters.
func (s letters) problem(code string, from, to int) Problem {
	quoted := s.runes[from:min(to, from+maxText)]
	return Problem{
		Code: code, Page: s.line.Page, Text: strings.TrimSpace(string(quoted)),
		Area: around(s.line.Chars[s.index[from] : s.index[to-1]+1]),
	}
}

// around is the smallest box that has those of all characters.
func around(chars []engine.Char) engine.Box {
	var left, top, right, bottom float64
	found := false
	for _, c := range chars {
		b := c.Box
		if b.W <= 0 || b.H <= 0 {
			continue
		}
		if !found {
			left, top, right, bottom, found = b.X, b.Y, b.X+b.W, b.Y+b.H, true
			continue
		}
		left, top = min(left, b.X), min(top, b.Y)
		right, bottom = max(right, b.X+b.W), max(bottom, b.Y+b.H)
	}
	return engine.Box{X: left, Y: top, W: right - left, H: bottom - top}
}
