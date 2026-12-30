// Package testpdf writes small PDF files for tests. Only tests import it.
package testpdf

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/shurco/gosign/pkg/pdf/engine"
)

// Page is one page of a file. Its content can use the font /F1, which is Helvetica.
type Page struct {
	W, H    float64
	Crop    [4]float64 // left, bottom, right, top; no crop box if all are 0
	Rotate  int
	Content string // operators; no content stream if empty
	Extra   string // more entries of the page dictionary, as they are
}

// File is a file with more in it than pages.
type File struct {
	Pages   []Page
	Catalog string   // more entries of the catalog
	Trailer string   // more entries of the trailer
	Objects []string // the objects 4, 5 and so on; everything else can refer to them
}

// firstObject is the number of the first entry of Objects.
const firstObject = 4

// Build writes a file that has only pages.
func Build(pages ...Page) []byte {
	return File{Pages: pages}.Build()
}

// Build writes a PDF 1.7 file with a correct cross-reference table.
func (f File) Build() []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R " + f.Catalog + " >>",
		"", // the page tree, when the numbers of the pages are known
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
	}
	objects = append(objects, f.Objects...)

	var kids strings.Builder
	for _, page := range f.Pages {
		contents := ""
		if page.Content != "" {
			objects = append(objects, Stream("", page.Content))
			contents = fmt.Sprintf("/Contents %d 0 R", len(objects))
		}
		crop := ""
		if page.Crop != [4]float64{} {
			crop = fmt.Sprintf("/CropBox [%g %g %g %g]", page.Crop[0], page.Crop[1], page.Crop[2], page.Crop[3])
		}
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %g %g] /Rotate %d %s %s %s >>",
			page.W, page.H, page.Rotate, crop, contents, page.Extra))
		fmt.Fprintf(&kids, "%d 0 R ", len(objects))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] /Resources << /Font << /F1 3 0 R >> >> >>", len(f.Pages), kids.String())

	var out, xref bytes.Buffer
	out.WriteString("%PDF-1.7\n")
	for i, object := range objects {
		fmt.Fprintf(&xref, "%010d 00000 n \n", out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	start := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n%strailer\n<< /Size %d /Root 1 0 R %s >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, xref.String(), len(objects)+1, f.Trailer, start)
	return out.Bytes()
}

// Stream is a stream object. entries go into its dictionary.
func Stream(entries, data string) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", entries, len(data), data)
}

// Line is a line of text for the content of a page. It starts at x, y, counted from the bottom left corner.
func Line(x, y float64, text string) string {
	return fmt.Sprintf("BT /F1 12 Tf %g %g Td (%s) Tj ET\n", x, y, text)
}

var start = sync.OnceValues(func() (*engine.Engine, error) {
	return engine.New(context.Background(), engine.Defaults)
})

// Engine is one engine for the whole test binary: its start takes a second or more.
func Engine(t testing.TB) *engine.Engine {
	t.Helper()
	e, err := start()
	if err != nil {
		t.Fatalf("start the engine: %v", err)
	}
	return e
}
