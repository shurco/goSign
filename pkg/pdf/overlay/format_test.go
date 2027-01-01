package overlay

import (
	"testing"

	"github.com/shurco/firmisto/internal/docform"
)

func TestFormatDate(t *testing.T) {
	for _, tt := range []struct{ value, pattern, want string }{
		{"2026-07-28", "DD/MM/YYYY", "28/07/2026"},
		{"2026-07-28", "MM/DD/YYYY", "07/28/2026"},
		{"2026-07-28", "YYYY-MM-DD", "2026-07-28"},
		{"2026-07-28", "MMM D, YYYY", "Jul 28, 2026"},
		{"2026-07-28", "MMMM D, YYYY", "July 28, 2026"},
		{"2026-07-28", "D MMM YYYY", "28 Jul 2026"},
		{"2026-07-08", "D.M.YY", "8.7.26"},
		{"2026-07-28T10:00:00Z", "DD.MM.YYYY", "28.07.2026"},
		{"2026-07-28", "", "28/07/2026"}, // the default pattern
		{"2026-07-28", "DD/MM/YYYY hh", "2026-07-28"},
		{"2026-07-28", "Monday", "2026-07-28"},
		{"2026-07-28", "-", "2026-07-28"},
		{"2026-13-01", "DD/MM/YYYY", "2026-13-01"},
		{"not-a-date", "DD/MM/YYYY", "not-a-date"},
		{"", "DD/MM/YYYY", ""},
	} {
		if got := formatDate(tt.value, tt.pattern); got != tt.want {
			t.Errorf("formatDate(%q, %q) = %q, want %q", tt.value, tt.pattern, got, tt.want)
		}
	}
}

func TestFormatNumber(t *testing.T) {
	for _, tt := range []struct{ value, format, want string }{
		{"1000.5", "comma", "1,000.5"},
		{"1000.5", "dot", "1.000,5"},
		{"1000.5", "space", "1 000,5"},
		{"1000.5", "usd", "$1,000.50"},
		{"1000.5", "eur", "€1.000,50"},
		{"1000.5", "gbp", "£1,000.50"},
		{"12.5", "percent", "12.5%"},
		{"1234567", "comma", "1,234,567"},
		{"123", "comma", "123"},
		{"-1234.56", "comma", "-1,234.56"},
		{"-123456", "comma", "-123,456"},
		{"1000", "", "1000"},
		{"1000", "none", "1000"},
		{"1000", "unknown", "1000"},
		{"abc", "comma", "abc"},
		{"NaN", "usd", "NaN"},
		{"Inf", "comma", "Inf"},
		{"", "comma", ""},
	} {
		if got := formatNumber(tt.value, tt.format); got != tt.want {
			t.Errorf("formatNumber(%q, %q) = %q, want %q", tt.value, tt.format, got, tt.want)
		}
	}
}

func TestTextIn(t *testing.T) {
	option := docform.Place{OptionID: "r"}
	for name, tt := range map[string]struct {
		field docform.Field
		place docform.Place
		value any
		want  string
	}{
		"no answer":       {docform.Field{Type: docform.TypeText}, docform.Place{}, nil, ""},
		"spaces around":   {docform.Field{Type: docform.TypeText}, docform.Place{}, "  Ann  Lee ", "Ann  Lee"},
		"large number":    {docform.Field{Type: docform.TypeNumber}, docform.Place{}, float64(12000000), "12000000"},
		"choices":         {docform.Field{Type: docform.TypeMultiple}, docform.Place{}, []any{"Red", "", "Blue"}, "Red, Blue"},
		"no choice":       {docform.Field{Type: docform.TypeMultiple}, docform.Place{}, []any{}, ""},
		"place of a mark": {docform.Field{Type: docform.TypeRadio}, option, "Red", ""},
		"checkbox":        {docform.Field{Type: docform.TypeCheckbox}, docform.Place{}, true, ""},
		"picture":         {docform.Field{Type: docform.TypeStamp}, docform.Place{}, "data:image/png;base64,", ""},
		"space in a cell": {docform.Field{Type: docform.TypeCells}, docform.Place{}, " A B", " A B"},
	} {
		if got := textIn(tt.field, tt.place, tt.value); got != tt.want {
			t.Errorf("%s: text = %q, want %q", name, got, tt.want)
		}
	}
}

func TestColorOf(t *testing.T) {
	for text, want := range map[string][3]uint8{"#FF8000": {255, 128, 0}, "0000ff": {0, 0, 255}, "": {}, "#FFF": {}, "red": {}, "#GG0000": {}} {
		r, g, b := colorOf(text)
		if got := [3]uint8{r, g, b}; got != want {
			t.Errorf("colorOf(%q) = %v, want %v", text, got, want)
		}
	}
}
