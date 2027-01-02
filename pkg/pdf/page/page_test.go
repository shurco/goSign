package page_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// letters is a file with one word on each page.
func letters(words ...string) []byte {
	pages := make([]testpdf.Page, len(words))
	for i, word := range words {
		pages[i] = testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, word)}
	}
	return testpdf.Build(pages...)
}

func assertText(t *testing.T, data []byte, want string) {
	t.Helper()
	if got := strings.Join(strings.Fields(testpdf.Text(t, data)), " "); got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestSplit_Count(t *testing.T) {
	want := []string{"ONE", "TWO", "THREE"}
	files, err := page.Split(t.Context(), testpdf.Engine(t), letters(want...))
	if err != nil || len(files) != len(want) {
		t.Fatalf("%d files, %v, want %d", len(files), err, len(want))
	}
	for i, file := range files {
		assertText(t, file, want[i])
		info, err := page.Inspect(t.Context(), testpdf.Engine(t), file)
		if err != nil || len(info.Pages) != 1 {
			t.Errorf("file %d: %d pages, %v, want 1", i, len(info.Pages), err)
		}
	}
}

func TestAppend_Order(t *testing.T) {
	file, err := page.Append(t.Context(), testpdf.Engine(t), letters("ONE", "TWO"), letters("THREE"), letters("FOUR", "FIVE"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, word := range testpdf.Words(t, file) {
		if word.Page != i {
			t.Errorf("%s is on page %d, want %d", word.Text, word.Page, i)
		}
		got = append(got, word.Text)
	}
	if want := "ONE TWO THREE FOUR FIVE"; strings.Join(got, " ") != want {
		t.Errorf("words = %v, want %s", got, want)
	}
}

func TestAppend_Refused(t *testing.T) {
	if _, err := page.Append(t.Context(), testpdf.Engine(t)); err == nil {
		t.Error("no files: no error")
	}
	if _, err := page.Append(t.Context(), testpdf.Engine(t), letters("ONE"), []byte("no PDF")); !errors.Is(err, engine.ErrDamaged) {
		t.Errorf("a damaged second file: error = %v, want ErrDamaged", err)
	}
}

// The place of the layer comes from the layer alone, the place of the page from the page alone.
func TestStamp_Position(t *testing.T) {
	for name, tc := range shapes {
		t.Run(name, func(t *testing.T) {
			base := shape(tc.page)
			layer := testpdf.Build(testpdf.Page{W: tc.size.W, H: tc.size.H, Content: testpdf.Line(30, 40, "LAYER")})
			file, err := page.Stamp(t.Context(), testpdf.Engine(t), base, layer)
			if err != nil {
				t.Fatal(err)
			}
			assertWords(t, testpdf.Words(t, file), append(testpdf.Words(t, base), testpdf.Words(t, layer)...))
		})
	}
}

func TestStamp_Pages(t *testing.T) {
	file, err := page.Stamp(t.Context(), testpdf.Engine(t), letters("ONE", "TWO"), testpdf.Build(
		testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 300, "FIRST")},
		testpdf.Page{W: 612.5, H: 791.5, Content: testpdf.Line(72, 300, "SECOND")}, // less than a point off
	))
	if err != nil {
		t.Fatal(err)
	}
	assertText(t, file, "ONE FIRST TWO SECOND")
}

func TestStamp_Refused(t *testing.T) {
	for name, layer := range map[string][]byte{
		"fewer pages":  letters("A"),
		"more pages":   letters("A", "B", "C"),
		"other size":   testpdf.Build(testpdf.Page{W: 612, H: 792}, testpdf.Page{W: 614, H: 792}),
		"other layout": testpdf.Build(testpdf.Page{W: 612, H: 792}, testpdf.Page{W: 792, H: 612}),
	} {
		if _, err := page.Stamp(t.Context(), testpdf.Engine(t), letters("ONE", "TWO"), layer); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
