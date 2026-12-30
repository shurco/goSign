package audit

import (
	"errors"
	"math"
	"strings"

	"github.com/signintech/gopdf"

	"github.com/shurco/gosign/pkg/pdf/font"
)

// A4 in points.
const (
	pageWidth  = 595.28
	pageHeight = 841.89
	margin     = 40.0
	width      = pageWidth - 2*margin
	bottom     = pageHeight - margin
)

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
	style    string
	text     string
}

// row is a line of columns. A long text gets more lines and makes the row higher.
type row struct {
	size    float64
	columns []column
	lines   [][]string // of each column
}

func (r row) count() int {
	count := 0
	for _, lines := range r.lines {
		count = max(count, len(lines))
	}
	return count
}

func (r row) lineHeight() float64 { return r.size * font.LineHeight }

func heightOf(rows []row) float64 {
	height := 0.0
	for _, r := range rows {
		height += float64(r.count()) * r.lineHeight()
	}
	return height
}

// lay wraps the texts of a row. Nothing is cut.
func (s *sheet) lay(size float64, columns ...column) (row, error) {
	r := row{size: size, columns: columns}
	for _, c := range columns {
		if err := font.Set(s.GoPdf, c.style, size, nil); err != nil {
			return row{}, err
		}
		lines, ok := font.Wrap(s.GoPdf, strings.TrimSpace(font.Clean(c.text)), c.width, math.MaxInt)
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
	if err := s.keep(heightOf([]row{r})); err != nil {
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
			if err := font.Set(s.GoPdf, c.style, r.size, nil); err != nil {
				return err
			}
			if err := font.Write(s.GoPdf, c.x, s.y, r.size, r.lines[j][i]); err != nil {
				return err
			}
		}
		s.y += r.lineHeight()
	}
	return nil
}

func (s *sheet) writeRows(rows []row) error {
	for _, r := range rows {
		if err := s.write(r); err != nil {
			return err
		}
	}
	return nil
}

func (s *sheet) writeText(size float64, style, text string) error {
	r, err := s.lay(size, column{margin, width, style, text})
	if err != nil {
		return err
	}
	return s.write(r)
}

// headingBlock is the height of a heading with the space around it.
const headingBlock = 2*gap + headingSize*font.LineHeight

// writeHeading starts a new page if there is no room for the heading and a few lines below it.
func (s *sheet) writeHeading(text string) error {
	if err := s.keep(headingBlock + 3*textSize*font.LineHeight); err != nil {
		return err
	}
	s.y += gap
	if err := s.writeText(headingSize, font.Bold, text); err != nil {
		return err
	}
	s.y += gap
	return nil
}

// drawRule draws a line below the block that ends here.
func (s *sheet) drawRule() {
	s.SetLineWidth(0.5)
	s.SetStrokeColor(153, 153, 153)
	s.Line(margin, s.y+gap/2, margin+width, s.y+gap/2)
	s.y += gap
}
