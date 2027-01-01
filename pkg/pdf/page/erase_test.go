package page_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/gosign/pkg/pdf/detect"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/pdf/page"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
	"github.com/shurco/gosign/pkg/pdf/text"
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
