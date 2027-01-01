package engine

import (
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// boxGrid is the size of the picture that places are measured on: a million points to a side.
const boxGrid = 1 << 20

// Box is a place on a page in parts 0..1 of the page as it is seen, from its top left corner.
type Box struct{ X, Y, W, H float64 }

// visibleBox is the place of a rectangle of a page on the page as it is seen: PDFium turns and crops it like
// the page.
func (d *Doc) visibleBox(page requests.Page, rect structs.FPDF_FS_RECTF) (Box, error) {
	x0, y0, err := d.onGrid(page, rect.Left, rect.Top)
	if err != nil {
		return Box{}, err
	}
	x1, y1, err := d.onGrid(page, rect.Right, rect.Bottom)
	if err != nil {
		return Box{}, err
	}
	left, right := min(x0, x1), max(x0, x1)
	top, bottom := min(y0, y1), max(y0, y1)
	return Box{X: left, Y: top, W: right - left, H: bottom - top}, nil
}

// onGrid is a point of the page in parts of the page as it is seen, cut off at its edges.
func (d *Doc) onGrid(page requests.Page, x, y float32) (float64, float64, error) {
	point, err := d.pdfium.FPDF_PageToDevice(&requests.FPDF_PageToDevice{
		Page: page, SizeX: boxGrid, SizeY: boxGrid, PageX: float64(x), PageY: float64(y),
	})
	if err != nil {
		return 0, 0, err
	}
	part := func(device int) float64 { return min(max(float64(device)/boxGrid, 0), 1) }
	return part(point.DeviceX), part(point.DeviceY), nil
}
