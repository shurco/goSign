package utils

import "strings"

// A spreadsheet takes a text for a formula by its first character. A quote counts too: after it the
// formula can follow. Where a cell starts is up to the list separator of the reader, which need not be the
// one of the file, so that a quoted cell can be split all the same.
const (
	formulaStarts  = "=+-@\t\r\""
	cellDelimiters = ",;\t\r\n"
)

// SpreadsheetCell keeps a spreadsheet from running a text of a person as a formula: an apostrophe goes
// before such a character at the start of the text and after every delimiter.
func SpreadsheetCell(text string) string {
	var safe strings.Builder
	start := true
	for _, r := range text {
		if start && strings.ContainsRune(formulaStarts, r) {
			safe.WriteByte('\'')
		}
		safe.WriteRune(r)
		start = strings.ContainsRune(cellDelimiters, r)
	}
	return safe.String()
}

// SpreadsheetText takes off the apostrophes that SpreadsheetCell has put in.
func SpreadsheetText(cell string) string {
	var text strings.Builder
	start := true
	for i, r := range cell {
		// The characters of formulaStarts have one byte each.
		if start && r == '\'' && i+1 < len(cell) && strings.IndexByte(formulaStarts, cell[i+1]) >= 0 {
			start = false
			continue
		}
		text.WriteRune(r)
		start = strings.ContainsRune(cellDelimiters, r)
	}
	return text.String()
}
