// Package text puts the characters of a PDF page into lines.
package text

import "github.com/shurco/firmisto/pkg/pdf/engine"

// Line is a line of a page as PDFium reads it.
type Line struct {
	Page  int // from 0
	First int // the number of Chars[0] among the characters of the page
	Chars []engine.Char
}

// Lines splits the characters of a page at the line breaks, which are not a part of any line.
func Lines(page int, chars []engine.Char) []Line {
	var lines []Line
	first := 0
	for i := 0; i <= len(chars); i++ {
		if i < len(chars) && chars[i].Rune != '\r' && chars[i].Rune != '\n' {
			continue
		}
		if i > first {
			lines = append(lines, Line{Page: page, First: first, Chars: chars[first:i]})
		}
		first = i + 1
	}
	return lines
}
