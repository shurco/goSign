package utils

import "testing"

func TestSpreadsheetCell(t *testing.T) {
	for text, want := range map[string]string{
		"": "", "a=b": "a=b", "Ann <a@b.c>": "Ann <a@b.c>", `the "best"`: `the "best"`,
		"=1+1": "'=1+1", "+1": "'+1", "-1": "'-1", "@x": "'@x",
		"x;=1": "x;'=1", "x,=1": "x,'=1",
		// A spreadsheet that splits at ";" reads `""=1+1` as an empty quoted text and a formula.
		`x;"=1+1;`: `x;'"=1+1;`,
		// Every delimiter counts, also one that is a trigger itself.
		"\t\t=1": "'\t'\t'=1",
	} {
		got := SpreadsheetCell(text)
		if got != want {
			t.Errorf("SpreadsheetCell(%q) = %q, want %q", text, got, want)
		}
		if back := SpreadsheetText(got); back != text {
			t.Errorf("SpreadsheetText(%q) = %q, want %q", got, back, text)
		}
	}
}
