package overlay

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

var letter = engine.Size{W: 612, H: 792}

// on is a document with one Letter page "p". Places without a page are on it.
func on(values map[string]any, fields ...docform.Field) Input {
	for _, field := range fields {
		for i := range field.Places {
			if field.Places[i].PageID == "" {
				field.Places[i].PageID = "p"
			}
		}
	}
	return Input{
		Form:   docform.Form{Pages: []docform.Page{{ID: "p"}}, Fields: fields},
		Pages:  map[string][]byte{"p": testpdf.Build(testpdf.Page{W: letter.W, H: letter.H})},
		Values: values,
	}
}

// at is a place on a Letter page in points.
func at(x, y, w, h float64) docform.Place {
	return docform.Place{X: x / letter.W, Y: y / letter.H, W: w / letter.W, H: h / letter.H}
}

func render(t *testing.T, in Input) (pdf []byte, missing string) {
	t.Helper()
	pdf, missing, err := Render(t.Context(), testpdf.Engine(t), in)
	if err != nil {
		t.Fatal(err)
	}
	return pdf, missing
}

// visible is a page as an upload stores it.
func visible(t *testing.T, p testpdf.Page) (file []byte, size engine.Size) {
	t.Helper()
	file, err := page.Normalize(t.Context(), testpdf.Engine(t), testpdf.Build(p))
	if err != nil {
		t.Fatal(err)
	}
	info, err := page.Inspect(t.Context(), testpdf.Engine(t), file)
	if err != nil {
		t.Fatal(err)
	}
	return file, info.Pages[0]
}

// holds reports whether the word is inside the place.
func (r rect) holds(w testpdf.Word) bool {
	const slack = 1
	return w.X >= r.x-slack && w.Y >= r.y-slack && w.X+w.W <= r.x+r.w+slack && w.Y+w.H <= r.y+r.h+slack
}

// textOf is the text of the words inside the place, without spaces: how poppler splits cells into words does not matter.
func textOf(words []testpdf.Word, r rect) string {
	var text strings.Builder
	for _, w := range words {
		if r.holds(w) {
			text.WriteString(w.Text)
		}
	}
	return text.String()
}

func unspaced(text string) string { return strings.Join(strings.Fields(text), "") }

// photo is a page as a picture. One pixel is one point.
func photo(t *testing.T, pdf []byte, page int) image.Image {
	t.Helper()
	var drawn []byte
	err := testpdf.Engine(t).Do(t.Context(), pdf, func(d *engine.Doc) (err error) {
		drawn, _, _, err = d.JPEG(page, 72)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(drawn))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// ink is the smallest rectangle with everything that is drawn in this part of the page.
func ink(img image.Image, in rect) image.Rectangle {
	var found image.Rectangle
	area := image.Rect(int(in.x), int(in.y), int(in.x+in.w+1), int(in.y+in.h+1)).Intersect(img.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y < 180 {
				found = found.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return found
}

func dataURL(t *testing.T, img image.Image) string {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}

// blue is a picture in one dark color.
func blue(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{B: 200, A: 255}), image.Point{}, draw.Src)
	return dataURL(t, img)
}
