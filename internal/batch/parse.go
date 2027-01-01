// Package batch sends one template to the people of a CSV file, a document to a row.
package batch

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/text/encoding/charmap"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Limits of a file.
const (
	MaxSize    = 2 << 20
	MaxRows    = 1000
	maxColumns = 100
	// maxColumnName is in characters: result.csv repeats the name before every error of its column.
	maxColumnName = 255
)

// encodings are the ones of a file that is not UTF-8, the sender chooses.
var encodings = map[string]*charmap.Charmap{"windows-1251": charmap.Windows1251, "windows-1252": charmap.Windows1252}

var bom = []byte("\ufeff")

// ErrTooLarge is the refusal of a file over MaxSize.
var ErrTooLarge = invalid("The file is larger than %d MB", MaxSize>>20)

// Table is what a CSV file holds.
type Table struct {
	Delimiter string
	Columns   []string
	Rows      []queries.BatchRow // only No and Cells
}

func invalid(format string, args ...any) error {
	return webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodeCSVInvalid, fmt.Sprintf(format, args...))
}

// Parse reads a CSV file with a header. The delimiter is the one of comma, semicolon and tab that the
// header has most of. The encoding is "" or "utf-8", or one of encodings.
func Parse(data []byte, encoding string) (Table, error) {
	if len(data) > MaxSize {
		return Table{}, ErrTooLarge
	}
	text, err := decode(data, encoding)
	if err != nil {
		return Table{}, err
	}
	if bytes.IndexByte(text, 0) >= 0 {
		return Table{}, invalid("The file has a zero byte: save it as CSV")
	}

	reader := csv.NewReader(bytes.NewReader(text))
	reader.Comma = delimiter(text)
	reader.FieldsPerRecord = -1

	table := Table{Delimiter: string(reader.Comma)}
	// number is the one of the row in a spreadsheet, which writes an empty row as delimiters only.
	for number := 1; ; number++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Table{}, invalid("The file is not correct CSV: %s", err)
		}
		cells := clean(record)
		if number == 1 {
			table.Columns = cells
			continue
		}
		if len(cells) == 0 {
			continue
		}
		if len(table.Rows) == MaxRows {
			return Table{}, invalid("The file has more than %d rows", MaxRows)
		}
		if len(cells) > maxColumns {
			return Table{}, invalid("Row %d has more than %d columns", number, maxColumns)
		}
		// A short row has empty cells at its end. A long one keeps them, and its check refuses it.
		if missing := len(table.Columns) - len(cells); missing > 0 {
			cells = append(cells, make([]string, missing)...)
		}
		table.Rows = append(table.Rows, queries.BatchRow{No: number, Cells: cells})
	}

	switch {
	case len(table.Columns) == 0:
		return Table{}, invalid("The first row of the file names its columns")
	case len(table.Columns) > maxColumns:
		return Table{}, invalid("The file has more than %d columns", maxColumns)
	case slices.ContainsFunc(table.Columns, func(name string) bool { return utf8.RuneCountInString(name) > maxColumnName }):
		return Table{}, invalid("The name of a column is longer than %d characters", maxColumnName)
	case len(table.Rows) == 0:
		return Table{}, invalid("The file has no rows")
	}
	return table, nil
}

// decode gives the file as UTF-8 without a byte order mark.
func decode(data []byte, encoding string) ([]byte, error) {
	encoding = strings.ToLower(encoding)
	table, known := encodings[encoding]
	if !known && encoding != "" && encoding != "utf-8" {
		return nil, invalid("The encoding is utf-8, windows-1251 or windows-1252")
	}
	// A byte order mark says what the file is, whatever has been chosen.
	if text, marked := bytes.CutPrefix(data, bom); marked {
		data, known = text, false
	}
	if known {
		return table.NewDecoder().Bytes(data)
	}
	if !utf8.Valid(data) {
		return nil, webutil.NewErrorData(fiber.StatusUnprocessableEntity, webutil.CodeCSVEncoding,
			"The file is not UTF-8: choose its encoding",
			map[string]any{"encodings": slices.Sorted(maps.Keys(encodings))})
	}
	return data, nil
}

// delimiter counts the candidates in the first line, outside of quotes.
func delimiter(text []byte) rune {
	count := map[rune]int{}
	quoted := false
	for _, r := range string(text) {
		if r == '"' {
			quoted = !quoted
		} else if !quoted && r == '\n' {
			break
		} else if !quoted {
			count[r]++
		}
	}
	best := ','
	for _, candidate := range []rune{';', '\t'} {
		if count[candidate] > count[best] {
			best = candidate
		}
	}
	return best
}

// clean trims the cells, takes off the apostrophes that result.csv has put before formulas, and drops
// the empty cells at the end.
func clean(record []string) []string {
	cells := make([]string, len(record))
	for i, cell := range record {
		cells[i] = utils.SpreadsheetText(strings.TrimSpace(cell))
	}
	for len(cells) > 0 && cells[len(cells)-1] == "" {
		cells = cells[:len(cells)-1]
	}
	return slices.Clip(cells)
}

// Result is the CSV file of the rows of a batch with what has happened to each, for a spreadsheet. Every
// cell is quoted, and what could be taken for a formula gets an apostrophe, see utils.SpreadsheetCell.
func Result(b queries.Batch, rows []queries.BatchRow) []byte {
	var out bytes.Buffer
	out.Write(bom) // or Excel reads the file in the encoding of the computer
	write := func(cells ...string) {
		for i, cell := range cells {
			if i > 0 {
				out.WriteString(b.Delimiter)
			}
			out.WriteString(`"` + strings.ReplaceAll(utils.SpreadsheetCell(cell), `"`, `""`) + `"`)
		}
		out.WriteString("\r\n")
	}

	write(append(slices.Clone(b.Columns), "row", "status", "document_id", "error")...)
	for _, row := range rows {
		cells := make([]string, len(b.Columns)) // the extra cells of a long row are not here: its error says so
		copy(cells, row.Cells)
		document := ""
		if row.State == queries.RowSent {
			document = row.DocumentID
		}
		var problems []string
		for _, problem := range row.Errors {
			if column, found := b.Mapping[problem.Target]; found && column < len(b.Columns) {
				problem.Message = b.Columns[column] + ": " + problem.Message
			}
			problems = append(problems, problem.Message)
		}
		write(append(cells, fmt.Sprint(row.No), row.State, document, strings.Join(problems, "; "))...)
	}
	return out.Bytes()
}
