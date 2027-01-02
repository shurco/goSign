package audit

import (
	"errors"
	"math"
	"strings"

	"github.com/signintech/gopdf"

	"github.com/shurco/firmisto/pkg/pdf/font"
)

// A4 in points.
const (
	pageWidth  = 595.28
	pageHeight = 841.89
	margin     = 42.0
	width      = pageWidth - 2*margin
	bottom     = pageHeight - margin
)

// rowPad is the room around the line below a row of a table.
const rowPad = 6.0

// sheet writes rows from the top to the bottom and starts a new page when there is no room.
type sheet struct {
	*gopdf.GoPdf          // the current page, a file of its own
	pages        [][]byte // the finished ones
	y            float64  // where the next row begins
	header       *row     // of the table that is written now: every new page begins with it
}

// column is a text in a part of the width.
type column struct {
	x, width float64
	face     face
	tone     tone
	text     string
	fallback bool // the face has not all characters of the text
}

// stroke is a line below a row. There is none without a width.
type stroke struct {
	width float64
	tone  tone
}

// row is a line of columns. A long text gets more lines and makes the row higher.
type row struct {
	size    float64
	columns []column
	lines   [][]string // of each column
	below   stroke
}

func (r row) count() int {
	count := 0
	for _, lines := range r.lines {
		count = max(count, len(lines))
	}
	return count
}

func (r row) lineHeight() float64 { return r.size * r.columns[0].face.line }

func (r row) height() float64 {
	height := float64(r.count()) * r.lineHeight()
	if r.below.width > 0 {
		height += rowPad
	}
	return height
}

func heightOf(rows []row) float64 {
	height := 0.0
	for _, r := range rows {
		height += r.height()
	}
	return height
}

// lay wraps the texts of a row. Nothing is cut.
func (s *sheet) lay(size float64, columns ...column) (row, error) {
	r := row{size: size, columns: columns}
	for i := range columns {
		c := &columns[i]
		text := strings.TrimSpace(font.Clean(c.text))
		if err := use(s.GoPdf, c.face, size, false); err != nil {
			return row{}, err
		}
		found, err := covers(s.GoPdf, text)
		if err != nil {
			return row{}, err
		}
		if c.fallback = !found; c.fallback {
			if err := use(s.GoPdf, c.face, size, true); err != nil {
				return row{}, err
			}
		}
		lines, ok := font.Wrap(s.GoPdf, text, c.width, math.MaxInt)
		if !ok {
			return row{}, errors.New("a column is narrower than a letter")
		}
		r.lines = append(r.lines, lines)
	}
	return r, nil
}

// newPage finishes the current page and starts the next one.
func (s *sheet) newPage() error {
	if s.GoPdf != nil {
		if err := s.finish(); err != nil {
			return err
		}
	}
	s.GoPdf = new(gopdf.GoPdf)
	s.Start(gopdf.Config{PageSize: gopdf.Rect{W: pageWidth, H: pageHeight}})
	s.AddPage()
	s.y = margin
	if s.header == nil {
		return nil
	}
	return s.write(*s.header)
}

func (s *sheet) finish() error {
	file, err := s.GetBytesPdfReturnErr()
	if err != nil {
		return err
	}
	s.pages = append(s.pages, file)
	return nil
}

// keep starts a new page if something of this height has no room on the current one.
func (s *sheet) keep(height float64) error {
	if s.y+height <= bottom || s.y == margin {
		return nil
	}
	return s.newPage()
}

// write draws a row. Only one that is higher than a page goes on on the next page.
func (s *sheet) write(r row) error {
	if err := s.keep(r.height()); err != nil {
		return err
	}
	for i := range r.count() {
		if s.y+r.lineHeight() > bottom {
			if err := s.newPage(); err != nil {
				return err
			}
		}
		for j, c := range r.columns {
			if i >= len(r.lines[j]) {
				continue
			}
			if err := use(s.GoPdf, c.face, r.size, c.fallback); err != nil {
				return err
			}
			s.SetTextColor(c.tone[0], c.tone[1], c.tone[2])
			s.SetXY(c.x, s.y+c.face.ascent*r.size)
			if err := s.Text(r.lines[j][i]); err != nil {
				return err
			}
		}
		s.y += r.lineHeight()
	}
	if r.below.width > 0 {
		s.drawLine(margin, margin+width, s.y+rowPad/2, r.below)
		s.y += rowPad
	}
	return nil
}

func (s *sheet) drawLine(from, to, y float64, line stroke) {
	s.SetLineWidth(line.width)
	s.SetStrokeColor(line.tone[0], line.tone[1], line.tone[2])
	s.Line(from, y, to, y)
}

func (s *sheet) writeRows(rows []row) error {
	for _, r := range rows {
		if err := s.write(r); err != nil {
			return err
		}
	}
	return nil
}

func (s *sheet) writeText(size float64, f face, text string) error {
	r, err := s.lay(size, column{x: margin, width: width, face: f, tone: ink, text: text})
	if err != nil {
		return err
	}
	return s.write(r)
}

// The space above and below a heading.
const (
	headingAbove = 20.0
	headingBelow = 6.0
)

// headingBlock is the height of a heading with the space around it.
var headingBlock = headingAbove + headingSize*display.line + headingBelow

// writeHeading starts a new page if there is no room for the heading and a few lines below it.
func (s *sheet) writeHeading(text string) error {
	if err := s.keep(headingBlock + 3*textSize*plain.line); err != nil {
		return err
	}
	s.y += headingAbove
	if err := s.writeText(headingSize, display, text); err != nil {
		return err
	}
	s.y += headingBelow
	return nil
}
