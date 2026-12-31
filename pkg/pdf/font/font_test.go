package font

import (
	"slices"
	"strings"
	"testing"

	"github.com/signintech/gopdf"
)

func newPDF() *gopdf.GoPdf {
	pdf := new(gopdf.GoPdf)
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	return pdf
}

func TestSet_Styles(t *testing.T) {
	pdf := newPDF()
	pdf.AddPage()
	for _, style := range []string{Regular, Bold, Italic, BoldItalic, Regular} {
		if err := Set(pdf, style, 10, nil); err != nil {
			t.Errorf("style %q: %v", style, err)
		}
	}
	if err := Set(pdf, "X", 10, nil); err == nil {
		t.Error("no error for an unknown style")
	}
}

func TestClean(t *testing.T) {
	if got, want := Clean("a\r\n\tb\x00\u200b\u202e\u00adc"), "a\n bc"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestWrap(t *testing.T) {
	pdf := newPDF()
	if err := Set(pdf, Regular, 10, nil); err != nil {
		t.Fatal(err)
	}
	letter, err := pdf.MeasureTextWidth("a")
	if err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		text    string
		letters float64 // the width of a line
		most    int
		want    []string // nil if there is no room
	}{
		"one line":             {"aaa", 3, 1, []string{"aaa"}},
		"at a space":           {"aaa aaa", 5, 2, []string{"aaa", "aaa"}},
		"inside a long word":   {"aaaaaaa", 3, 3, []string{"aaa", "aaa", "a"}},
		"long word at the end": {"aa aaaaa", 4, 3, []string{"aa", "aaaa", "a"}},
		"line breaks":          {"a\n\na", 3, 3, []string{"a", "", "a"}},
		"space at the end":     {"aaa ", 3, 1, []string{"aaa"}},
		"too many lines":       {"aaa aaa", 3, 1, nil},
		"too many breaks":      {"a\na\na", 3, 2, nil},
		"narrow":               {"a", 0.5, 9, nil},
		"no line":              {"a", 3, 0, nil},
	} {
		t.Run(name, func(t *testing.T) {
			lines, ok := Wrap(pdf, tc.text, tc.letters*letter+0.01, tc.most)
			if ok != (tc.want != nil) || !slices.Equal(lines, tc.want) {
				t.Errorf("lines = %q, %t, want %q", strings.Join(lines, "|"), ok, strings.Join(tc.want, "|"))
			}
		})
	}
}
