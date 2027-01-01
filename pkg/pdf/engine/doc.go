package engine

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	pdfium_errors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// jpegQuality keeps small text readable.
const jpegQuality = 85

// Size is the size of a page in points as the page is seen: after the crop box and the rotation.
type Size struct{ W, H float64 }

// Doc is an open file. Pages count from 0. It is valid inside the function that Do calls, on one goroutine.
type Doc struct {
	*session
	ref   references.FPDF_DOCUMENT
	pages int
}

// session is one instance of PDFium with the files that one Do has open.
type session struct {
	pdfium pdfium.Pdfium
	limits Config
	saved  int64 // bytes of all files that Save returned

	objects    int       // what is left of MaxObjects
	eraseUntil time.Time // see Config.EraseTime
}

// spend takes n objects from the budget of the Do, and is false if it has not so many. Then none are left.
func (s *session) spend(n int) bool {
	if n > s.objects {
		s.objects = 0
		return false
	}
	s.objects -= n
	return true
}

// damaged marks an error of PDFium as a fault of the file. The lines after the first are a WebAssembly stack.
func damaged(action string, err error) error {
	reason, _, _ := strings.Cut(err.Error(), "\n")
	return fmt.Errorf("%w: %s: %s", ErrDamaged, action, reason)
}

func (s *session) open(data []byte) (*Doc, error) {
	if int64(len(data)) > s.limits.MaxBytes {
		return nil, ErrTooLarge
	}
	opened, err := s.pdfium.OpenDocument(&requests.OpenDocument{File: &data})
	if errors.Is(err, pdfium_errors.ErrPassword) || errors.Is(err, pdfium_errors.ErrSecurity) {
		return nil, ErrEncrypted
	}
	if err != nil {
		return nil, damaged("open", err)
	}

	d := &Doc{session: s, ref: opened.Document}
	if err := d.check(); err != nil {
		return nil, err
	}
	return d, nil
}

// check refuses a file before anything reads the content of its pages.
func (d *Doc) check() error {
	security, err := d.pdfium.FPDF_GetSecurityHandlerRevision(&requests.FPDF_GetSecurityHandlerRevision{Document: d.ref})
	if err != nil {
		return damaged("read the encryption", err)
	}
	if security.SecurityHandlerRevision != -1 {
		return ErrEncrypted
	}

	count, err := d.pdfium.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.ref})
	if err != nil {
		return damaged("count the pages", err)
	}
	if count.PageCount == 0 {
		return damaged("count the pages", errors.New("there is none"))
	}
	if count.PageCount > d.limits.MaxPages {
		return ErrTooManyPages
	}
	for page := range count.PageCount {
		size, err := d.Size(page)
		if err != nil {
			return err
		}
		if !(max(size.W, size.H) <= d.limits.MaxSidePt) { // also refuses NaN
			return ErrTooLarge
		}
	}
	d.pages = count.PageCount
	return nil
}

// Pages is the number of pages.
func (d *Doc) Pages() int { return d.pages }

// Size is the size of a page.
func (d *Doc) Size(page int) (Size, error) {
	size, err := d.pdfium.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: d.ref, Index: page})
	if err != nil {
		return Size{}, damaged("read the size of a page", err)
	}
	return Size{W: size.Width, H: size.Height}, nil
}

// Open opens one more file in the same instance. It has to stay within the same limits.
func (d *Doc) Open(data []byte) (*Doc, error) { return d.open(data) }

// New makes an empty file in the same instance.
func (d *Doc) New() (*Doc, error) {
	created, err := d.pdfium.FPDF_CreateNewDocument(&requests.FPDF_CreateNewDocument{})
	if err != nil {
		return nil, damaged("make a file", err)
	}
	return &Doc{session: d.session, ref: created.Document}, nil
}

// Save returns the file. All files that one Do saves have MaxBytes together: with one file for each page,
// a picture that all pages share is copied into every file, so a small upload could grow without end.
//
// A file with active content is an error. AddPage leaves the actions of a page behind, but copies its pictures and
// forms with everything that they refer to.
func (d *Doc) Save() ([]byte, error) {
	out := limitedBuffer{left: d.limits.MaxBytes - d.saved}
	_, err := d.pdfium.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{
		Document:   d.ref,
		Flags:      requests.SaveFlagNoIncremental,
		FileWriter: &out,
	})
	if out.full {
		return nil, ErrTooLarge
	}
	if err != nil {
		return nil, damaged("save", err)
	}
	d.saved += int64(out.Len())

	found, err := readContent(bytes.NewReader(out.Bytes()))
	if err != nil {
		return nil, damaged("check the saved file", err)
	}
	if found.isActive() {
		return nil, ErrActiveContent
	}
	return out.Bytes(), nil
}

// limitedBuffer refuses to grow over a limit.
type limitedBuffer struct {
	bytes.Buffer
	left int64
	full bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.left -= int64(len(p))
	if b.left < 0 {
		b.full = true
		return 0, ErrTooLarge
	}
	return b.Buffer.Write(p)
}

// JPEG draws a page. It lowers dpi until the picture fits into MaxPixels: a large drawing is a normal file.
func (d *Doc) JPEG(page, dpi int) (img []byte, w, h int, err error) {
	dpi, err = d.fittingDPI(page, dpi)
	if err != nil {
		return nil, 0, 0, err
	}

	drawn, err := d.pdfium.RenderToFile(&requests.RenderToFile{
		RenderPageInDPI: &requests.RenderPageInDPI{
			Page:        d.page(page),
			DPI:         dpi,
			RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT,
		},
		OutputFormat:  requests.RenderToFileOutputFormatJPG,
		OutputTarget:  requests.RenderToFileOutputTargetBytes,
		OutputQuality: jpegQuality,
	})
	if err != nil {
		return nil, 0, 0, damaged("draw a page", err)
	}
	return *drawn.ImageBytes, drawn.Width, drawn.Height, nil
}

// fittingDPI lowers dpi until the picture of the page fits into MaxPixels.
func (d *Doc) fittingDPI(page, dpi int) (int, error) {
	size, err := d.Size(page)
	if err != nil {
		return 0, err
	}
	return fitting(size, dpi, d.limits.MaxPixels), nil
}

// fitting is dpi, lowered until the picture of a page of the size has at most so many pixels.
func fitting(size Size, dpi, most int) int {
	pixels := func(side float64) int { return int(math.Ceil(side * float64(dpi) / 72)) }
	for dpi > 1 && pixels(size.W)*pixels(size.H) > most {
		dpi--
	}
	return dpi
}

// onLoadedPage gives visit a page that is loaded anew from its content. A page that is asked for by its
// number can be the one that was loaded before the content has changed. Changes to the objects of a loaded
// page are kept in the file only when its content is written.
func (d *Doc) onLoadedPage(index int, visit func(requests.Page) error) error {
	loaded, err := d.pdfium.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: d.ref, Index: index})
	if err != nil {
		return damaged("load a page", err)
	}
	err = visit(requests.Page{ByReference: &loaded.Page})
	_, closing := d.pdfium.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: loaded.Page})
	if err == nil && closing != nil {
		err = damaged("close a page", closing)
	}
	return err
}

func (d *Doc) page(index int) requests.Page {
	return requests.Page{ByIndex: &requests.PageByIndex{Document: d.ref, Index: index}}
}
