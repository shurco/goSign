package overlay

import (
	"errors"
	"math"
	"unicode/utf8"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/font"
)

const (
	defaultSize = 10  // of the type, in points
	minSize     = 6.0 // smaller type is hard to read
	sizeStep    = 0.5
	padding     = 2.0  // between a text and the sides of its place
	tolerance   = 0.01 // points: the sizes of a page in the database and in the file may differ a little
)

// ErrNoRoom means that a place is too small for its answer. Fit finds it before somebody signs.
var ErrNoRoom = errors.New("the answer has no room in its place")

// rect is a part of a page in points, from its top left corner.
type rect struct{ x, y, w, h float64 }

// rectOf is where the place is on a page of this size. It never leaves the page.
func rectOf(place docform.Place, size engine.Size) rect {
	part := func(v float64) float64 { return max(0, min(1, v)) }
	x, y := part(place.X), part(place.Y)
	return rect{x: x * size.W, y: y * size.H, w: min(part(place.W), 1-x) * size.W, h: min(part(place.H), 1-y) * size.H}
}

// block is a text in lines, with the size of its type.
type block struct {
	lines []string
	size  float64
}

// layOut wraps a text into the place. If it has no room, the type gets smaller, down to minSize or to the size that
// the author wants if that is less. Drawing and Fit both use it, so what Fit accepts can be drawn.
func (p pen) layOut(text string, look docform.Look, in rect) (block, error) {
	size := sizeOf(look)
	smallest := min(size, minSize)
	size = min(size, math.Floor((in.h+tolerance)/font.LineHeight/sizeStep)*sizeStep) // one line has to have room
	for ; size >= smallest; size -= sizeStep {
		if err := font.Set(p.GoPdf, styleOf(look.Style), size, p.missing); err != nil {
			return block{}, err
		}
		most := int((in.h + tolerance) / (size * font.LineHeight))
		if lines, ok := font.Wrap(p.GoPdf, text, in.w-2*padding+tolerance, most); ok {
			return block{lines, size}, nil
		}
	}
	return block{}, ErrNoRoom
}

func sizeOf(look docform.Look) float64 {
	if look.Size <= 0 {
		return defaultSize
	}
	return float64(look.Size)
}

// hasRoom gives an error if the text of the answer has no room in the place. Pictures and marks always have.
func (p pen) hasRoom(field docform.Field, place docform.Place, value any, in rect) error {
	text := textIn(field, place, value)
	switch {
	case text == "":
		return nil
	case field.Type == docform.TypeCells:
		return checkCells(text, place, in)
	}
	_, err := p.layOut(text, field.Look, in)
	return err
}

// checkCells: the form limits the answer to the cells of the first place, another one may have less.
func checkCells(text string, place docform.Place, in rect) error {
	if utf8.RuneCountInString(text) > place.Cells || in.w <= 0 || in.h <= 0 {
		return ErrNoRoom
	}
	return nil
}
