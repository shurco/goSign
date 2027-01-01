package page_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/detect"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
	"github.com/shurco/firmisto/pkg/pdf/text"
)

// allTags takes out every tag of a page.
func allTags(n int, chars []engine.Char, _ bool) (spans []engine.Span) {
	tags, _ := detect.Tags(text.Lines(n, chars))
	for _, tag := range tags {
		spans = append(spans, engine.Span{From: tag.From, To: tag.To, Area: tag.Area})
	}
	return spans
}

func erased(t *testing.T, content string) (file []byte, covered bool) {
	t.Helper()

	data := testpdf.Build(testpdf.Page{W: 612, H: 792, Content: content})
	file, covered, err := page.NormalizeErasing(t.Context(), testpdf.Engine(t), data, allTags)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return file, covered
}

func shows(t *testing.T, file []byte) []byte {
	t.Helper()

	pictures, err := testpdf.Shown(t.Context(), testpdf.Engine(t), file)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return pictures[0]
}

// A tag that has its text objects to itself is not in the file any more: one object, several as Word and
// LibreOffice write a line, and one next to other text.
func TestTags_NotInFinalText(t *testing.T) {
	content := testpdf.Line(72, 700, "{{signature signer=Client}}") +
		"BT /F1 12 Tf 72 660 Td ({{te) Tj (xt name=a}}) Tj ET\n" +
		"BT /F1 12 Tf 72 620 Td [(Name: )] TJ [({{da) -15 (te}})] TJ ET\n" +
		testpdf.Line(72, 580, "Agreement")

	file, covered := erased(t, content)

	if read := testpdf.Text(t, file); strings.Contains(read, "{") || strings.Contains(read, "}") ||
		!strings.Contains(read, "Name:") || !strings.Contains(read, "Agreement") {
		t.Errorf("text = %q", read)
	}
	if covered {
		t.Error("nothing had to be covered")
	}
}

// A tag in one object with other text cannot be removed: a white rectangle hides it.
func TestTags_Covered(t *testing.T) {
	file, covered := erased(t, testpdf.Line(72, 700, "Sign on {{date}} here"))

	if !covered {
		t.Error("covered = false")
	}
	if read := testpdf.Text(t, file); !strings.Contains(read, "{{date}}") {
		t.Errorf("text = %q", read)
	}
	words := testpdf.Words(t, file)
	if !slices.ContainsFunc(words, func(w testpdf.Word) bool { return w.Text == "here" }) {
		t.Errorf("words = %+v", words)
	}
}

// PDFium loses shadings, inline images and the spacing of characters when it writes a page anew. Such a page
// keeps its content, and its tags are covered.
func TestTags_PageKeptWhenRewritingChangesIt(t *testing.T) {
	image := "q 40 0 0 40 400 500 cm BI /W 2 /H 2 /CS /G /BPC 8 ID \x00\xff\xff\x00 EI Q\n"
	spaced := "BT /F1 12 Tf 3 Tc 72 600 Td (Spaced apart) Tj ET\n"
	tag := testpdf.Line(72, 700, "{{signature}}")

	file, covered := erased(t, image+spaced+tag)
	without, _ := erased(t, image+spaced)

	if !covered {
		t.Error("covered = false")
	}
	if !bytes.Equal(shows(t, file), shows(t, without)) {
		t.Error("the page looks different from one without the tag")
	}
}

// limited is an engine with other limits than the defaults.
func limited(t *testing.T, change func(*engine.Config)) *engine.Engine {
	t.Helper()

	c := engine.Defaults
	change(&c)
	e, err := engine.New(t.Context(), c)
	if err != nil {
		t.Fatalf("start the engine: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

// A value drawn with more objects than the budget is a limit of the file, not damage.
func TestInspect_ValueOverTheBudget(t *testing.T) {
	data := testpdf.Form(testpdf.Field{
		Entries: "/FT /Tx /T (name) /V (JOHN)", Appearance: strings.Repeat("0 0 2 2 re S ", 60),
	}).Build()

	_, err := page.Inspect(t.Context(), limited(t, func(c *engine.Config) { c.MaxObjects = 50 }), data)

	if !errors.Is(err, engine.ErrTooManyFields) || errors.Is(err, engine.ErrDamaged) {
		t.Errorf("err = %v, want ErrTooManyFields", err)
	}
}

// A tag that has its object to itself stays and is covered when its removal would cost too much, or when
// the page is too large to be compared with what it was.
func TestTags_CoveredWithoutRewriting(t *testing.T) {
	content := testpdf.Line(72, 700, "{{date}}") + strings.Repeat(testpdf.Line(72, 100, "x"), 60)
	for name, tc := range map[string]struct {
		limit func(*engine.Config)
		side  float64
	}{
		"more objects than the budget": {func(c *engine.Config) { c.MaxObjects = 50 }, 792},
		"no time for it":               {func(c *engine.Config) { c.EraseTime = 0 }, 792},
		"a page too large to compare":  {func(*engine.Config) {}, 3000},
	} {
		t.Run(name, func(t *testing.T) {
			data := testpdf.Build(testpdf.Page{W: tc.side, H: tc.side, Content: content})

			file, covered, err := page.NormalizeErasing(t.Context(), limited(t, tc.limit), data, allTags)

			if err != nil || !covered || !strings.Contains(testpdf.Text(t, file), "{{date}}") {
				t.Errorf("covered = %v, %v, want the tag covered and still there", covered, err)
			}
		})
	}
}
