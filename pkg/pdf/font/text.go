package font

import (
	"strings"
	"unicode"

	"github.com/signintech/gopdf"
)

// Clean removes the characters that nobody can see: they have no glyph and would be drawn as frames. Line breaks stay.
func Clean(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.In(r, unicode.Cc, unicode.Cf):
			return -1
		}
		return r
	}, text)
}

// Wrap breaks a text into lines that are not wider than width with the current font: at line breaks, at spaces, and
// inside a word that is longer than a line. It gives up with false when there are more lines than most, or when one
// character is wider than a line.
func Wrap(pdf *gopdf.GoPdf, text string, width float64, most int) (lines []string, ok bool) {
	widths := map[rune]float64{}
	widthOf := func(r rune) float64 {
		w, known := widths[r]
		if !known {
			w, _ = pdf.MeasureTextWidth(string(r)) // fails only for a broken font
			widths[r] = w
		}
		return w
	}
	for paragraph := range strings.SplitSeq(text, "\n") {
		if lines, ok = wrapParagraph(lines, []rune(paragraph), width, most, widthOf); !ok {
			return nil, false
		}
	}
	return lines, true
}

// wrapParagraph adds the lines of a text without line breaks.
func wrapParagraph(lines []string, text []rune, width float64, most int, widthOf func(rune) float64) ([]string, bool) {
	start, space, used := 0, -1, 0.0 // of the line: its first character, its last space, its width
	for i := 0; i < len(text); i++ {
		used += widthOf(text[i])
		if text[i] == ' ' {
			space = i // it may stand outside, nobody sees it
			continue
		}
		if used <= width {
			continue
		}
		end, next := i, i
		if space > start {
			end, next = space, space+1
		}
		if end == start || len(lines) == most {
			return nil, false
		}
		lines = append(lines, strings.TrimRight(string(text[start:end]), " "))
		start, space, used = next, -1, 0
		i = next - 1
	}
	if len(lines) == most {
		return nil, false
	}
	return append(lines, strings.TrimRight(string(text[start:]), " ")), true
}
