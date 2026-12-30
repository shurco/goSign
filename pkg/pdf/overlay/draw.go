package overlay

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/pkg/pdf/font"
	"github.com/shurco/gosign/pkg/pdf/picture"
)

const (
	numberSize = 8.0 // of the number of a signature, in points
	numberPart = 0.3 // of the height of the place at most
)

// draw puts the answer into one place of its field. Number is the number of a signature, if there is one.
func (p pen) draw(field docform.Field, place docform.Place, value any, number string, in rect) error {
	switch {
	case isPicture(field):
		if !field.Look.ShowID {
			number = ""
		}
		return p.drawPicture(value, number, in)
	case isMark(field, place):
		if isMarked(field, place, value) {
			p.drawMark(in)
		}
		return nil
	}

	text := textIn(field, place, value)
	if text == "" {
		return nil
	}
	p.SetTextColor(colorOf(field.Look.Color))
	if field.Type == docform.TypeCells {
		return p.drawCells(text, field.Look, place, in)
	}
	return p.drawText(text, field.Look, in)
}

// drawText puts the text in the middle of the height of the place.
func (p pen) drawText(text string, look docform.Look, in rect) error {
	laid, err := p.layOut(text, look, in)
	if err != nil {
		return err
	}
	lineHeight := laid.size * font.LineHeight
	y := in.y + (in.h-lineHeight*float64(len(laid.lines)))/2
	for _, line := range laid.lines {
		width, err := p.MeasureTextWidth(line)
		if err != nil {
			return err
		}
		x := in.x + padding
		switch look.Align {
		case "center":
			x = in.x + (in.w-width)/2
		case "right":
			x = in.x + in.w - padding - width
		}
		if err := font.Write(p.GoPdf, x, y, laid.size, line); err != nil {
			return err
		}
		y += lineHeight
	}
	return nil
}

// drawCells puts one character in the middle of each cell. The type gets as small as the cells want: the answer cannot
// be made shorter.
func (p pen) drawCells(text string, look docform.Look, place docform.Place, in rect) error {
	if err := checkCells(text, place, in); err != nil {
		return err
	}
	cell := in.w / float64(place.Cells)
	size := min(sizeOf(look), in.h/font.LineHeight)
	if err := font.Set(p.GoPdf, styleOf(look.Style), size, p.missing); err != nil {
		return err
	}
	runes := []rune(text)
	widths := make([]float64, len(runes))
	widest := cell
	for i, r := range runes {
		var err error
		if widths[i], err = p.MeasureTextWidth(string(r)); err != nil {
			return err
		}
		widest = max(widest, widths[i])
	}
	scale := cell / widest // the width of a letter grows with its size
	size *= scale
	if err := p.SetFontSize(size); err != nil {
		return err
	}
	y := in.y + (in.h-size*font.LineHeight)/2
	for i, r := range runes {
		x := in.x + cell*float64(i) + (cell-widths[i]*scale)/2
		if err := font.Write(p.GoPdf, x, y, size, string(r)); err != nil {
			return err
		}
	}
	return nil
}

// drawPicture draws the data URL of a picture, and the number of the signature in a line below it.
func (p pen) drawPicture(value any, number string, in rect) error {
	url, _ := value.(string)
	if url == "" {
		return nil
	}
	_, encoded, _ := strings.Cut(url, ";base64,")
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("read the picture: %w", err)
	}
	if number != "" {
		line, err := p.drawNumber(number, in)
		if err != nil {
			return err
		}
		in.h -= line
	}
	return picture.Draw(p.GoPdf, data, in.x, in.y, in.w, in.h)
}

// drawNumber writes the number at the bottom of the place and returns the height of its line.
func (p pen) drawNumber(number string, in rect) (float64, error) {
	size := min(numberSize, in.h*numberPart/font.LineHeight)
	if err := font.Set(p.GoPdf, font.Regular, size, p.missing); err != nil {
		return 0, err
	}
	width, err := p.MeasureTextWidth(number)
	if err != nil {
		return 0, err
	}
	if width > in.w {
		size *= in.w / width
		if err := p.SetFontSize(size); err != nil {
			return 0, err
		}
	}
	line := size * font.LineHeight
	p.SetTextColor(0, 0, 0)
	return line, font.Write(p.GoPdf, in.x, in.y+in.h-line, size, number)
}

// drawMark draws a check mark in the middle of the place. It is a drawing and needs no letter of the font.
func (p pen) drawMark(in rect) {
	size := min(in.w, in.h) * 0.6
	x, y := in.x+in.w/2, in.y+in.h/2
	p.SetLineWidth(max(0.5, size*0.14))
	p.SetStrokeColor(17, 24, 39)
	p.Line(x-0.32*size, y+0.05*size, x-0.08*size, y+0.30*size)
	p.Line(x-0.08*size, y+0.30*size, x+0.36*size, y-0.28*size)
}
