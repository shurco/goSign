package batch

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/text/encoding/charmap"

	"github.com/shurco/firmisto/internal/queries"
)

func parse(t *testing.T, data, encoding string) Table {
	t.Helper()

	table, err := Parse([]byte(data), encoding)
	if err != nil {
		t.Fatalf("Parse(%q): %v", data, err)
	}
	return table
}

func cells(table Table) (all [][]string) {
	for _, row := range table.Rows {
		all = append(all, row.Cells)
	}
	return all
}

func TestParse_Delimiters(t *testing.T) {
	want := [][]string{{"Ann", "a,b;c"}}
	for delimiter, data := range map[string]string{
		",":  "name,note\nAnn,\"a,b;c\"\n",
		";":  "name;note\r\nAnn;\"a,b;c\"\r\n",
		"\t": "name\tnote\nAnn\ta,b;c\n",
	} {
		table := parse(t, data, "")
		if table.Delimiter != delimiter || !slices.Equal(table.Columns, []string{"name", "note"}) || !slices.EqualFunc(cells(table), want, slices.Equal) {
			t.Errorf("%q: %+v, want the delimiter %q and the cells %q", data, table, delimiter, want)
		}
	}
	// A delimiter inside quotes of the header does not count.
	if table := parse(t, "\"a;b;c\",d\n1,2\n", ""); table.Delimiter != "," || len(table.Columns) != 2 {
		t.Errorf("quoted header: %+v", table)
	}
}

func TestParse_CP1251(t *testing.T) {
	data, err := charmap.Windows1251.NewEncoder().String("ФИО;Почта\nАнна Лебедева;anna@example.ru\n")
	if err != nil {
		t.Fatal(err)
	}

	_, err = Parse([]byte(data), "")
	if fiberErr, ok := errors.AsType[*fiber.Error](err); !ok || fiberErr.Code != fiber.StatusUnprocessableEntity {
		t.Fatalf("a file that is not UTF-8: %v, want 422", err)
	}
	table := parse(t, data, "windows-1251")
	if table.Columns[0] != "ФИО" || table.Rows[0].Cells[0] != "Анна Лебедева" {
		t.Errorf("read as windows-1251: %+v", table)
	}
	// The byte order mark says UTF-8, whatever was chosen.
	if table := parse(t, "\ufeffФИО\nАнна\n", "windows-1251"); table.Columns[0] != "ФИО" || table.Rows[0].Cells[0] != "Анна" {
		t.Errorf("with a byte order mark: %+v", table)
	}
}

func TestParse_Rows(t *testing.T) {
	table := parse(t, "a,b,,\n 1 ,2\n,,\n3\n4,5,6\n'=7,'+8\n", "")
	want := [][]string{{"1", "2"}, {"3", ""}, {"4", "5", "6"}, {"=7", "+8"}}
	if !slices.Equal(table.Columns, []string{"a", "b"}) || !slices.EqualFunc(cells(table), want, slices.Equal) {
		t.Fatalf("%+v, want the columns a, b and %q", table, want)
	}
	// The empty row of the spreadsheet is skipped and counted.
	var numbers []int
	for _, row := range table.Rows {
		numbers = append(numbers, row.No)
	}
	if !slices.Equal(numbers, []int{2, 4, 5, 6}) {
		t.Errorf("row numbers %v", numbers)
	}
}

func TestParse_Refused(t *testing.T) {
	for name, data := range map[string]string{
		"empty":            "",
		"only a header":    "name\n",
		"too many rows":    "name\n" + strings.Repeat("a\n", MaxRows+1),
		"too many columns": strings.Repeat("c,", maxColumns+1) + "\n1\n",
		"too long a row":   "a\n" + strings.Repeat("1,", maxColumns+1) + "\n",
		"too long a name":  "a," + strings.Repeat("ф", maxColumnName+1) + "\n1,2\n",
		"too large":        "name\n" + strings.Repeat("a", MaxSize),
		"zero byte":        "name\na\x00b\n",
		"broken quotes":    "name\n\"a\n",
	} {
		if _, err := Parse([]byte(data), ""); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := Parse([]byte("name\nAnn\n"), "koi8-r"); err == nil {
		t.Error("an unknown encoding: no error")
	}
	if table := parse(t, "name\n"+strings.Repeat("a\n", MaxRows), ""); len(table.Rows) != MaxRows {
		t.Errorf("%d rows, want %d", len(table.Rows), MaxRows)
	}
}

func TestResult_FormulaEscaped(t *testing.T) {
	b := queries.Batch{Delimiter: ";", Columns: []string{"=name", "note"}, Mapping: map[string]int{"signer.first.email": 1}}
	out := Result(b, []queries.BatchRow{
		{No: 2, Cells: []string{"=1+1", `+7 "x"`}, State: queries.RowSent, DocumentID: "id"},
		{No: 3, Cells: []string{"-2", "@sum"}, State: queries.RowInvalid, DocumentID: "not shown",
			Errors: []queries.RowError{{Target: "signer.first.email", Code: codeInvalidEmail, Message: "Bad"}}},
	})

	want := "\ufeff" +
		`"'=name";"note";"row";"status";"document_id";"error"` + "\r\n" +
		`"'=1+1";"'+7 ""x""";"2";"sent";"id";""` + "\r\n" +
		`"'-2";"'@sum";"3";"invalid";"";"note: Bad"` + "\r\n"
	if string(out) != want {
		t.Fatalf("result:\n%s\nwant:\n%s", out, want)
	}
	// The next upload reads the values without the apostrophe.
	table, err := Parse(out, "")
	if err != nil || table.Rows[0].Cells[0] != "=1+1" || table.Columns[0] != "=name" || !bytes.HasPrefix(out, bom) {
		t.Errorf("read again: %+v, %v", table, err)
	}
}

// A quote after a delimiter does not bring a formula through, also with another list separator than the
// one of the file.
func TestResult_QuoteAfterDelimiter(t *testing.T) {
	const bypass = `x;"=1+1;`
	out := Result(queries.Batch{Delimiter: ",", Columns: []string{"name"}},
		[]queries.BatchRow{{No: 2, Cells: []string{bypass}, State: queries.RowReady}})

	if !strings.Contains(string(out), `"x;'""=1+1;"`) {
		t.Fatalf("result:\n%s", out)
	}
	table, err := Parse(out, "")
	if err != nil || table.Rows[0].Cells[0] != bypass {
		t.Errorf("read again: %+v, %v", table, err)
	}
}
