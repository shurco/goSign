package engine

import (
	"time"
	"unicode"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
)

// Span is a run of characters of a page, [From, To) as Text numbers them, and the place that they take.
type Span struct {
	From, To int
	Area     Box
}

// Erase takes the spans out of a page. It removes the text objects that have nothing but characters of the
// spans, on a copy of the page, and returns the copy. PDFium writes the content of a page anew for that and
// loses what it does not know: shadings, inline images, patterns, the spacing of characters. So the copy is
// only returned if it looks like the page everywhere outside the spans; else it is nil and the page stays as
// it is. covers are the places of the spans whose characters are still there, for the caller to paint over.
//
// The page is not written anew, and all places are to be covered, when it is too large to be compared, when
// the Do has no budget of objects left, and after EraseTime.
func (d *Doc) Erase(page int, spans []Span) (clean *Doc, covers []Box, err error) {
	areas := make([]Box, len(spans))
	for i, s := range spans {
		areas[i] = s.Area
	}
	size, err := d.Size(page)
	if err != nil {
		return nil, nil, err
	}
	// A page that cannot be drawn at compareDPI cannot be checked well enough after it was written anew.
	if d.objects <= 0 || !time.Now().Before(d.eraseUntil) || fitting(size, compareDPI, comparePixels) < compareDPI {
		return nil, areas, nil
	}
	one, err := d.copyPage(page)
	if err != nil {
		return nil, nil, err
	}
	covers, removed, err := one.removeText(spans, areas)
	if err != nil {
		return nil, nil, err
	}
	if !removed {
		return nil, areas, one.Close()
	}
	return one, covers, nil
}

// copyPage is the page as a file of its own. Writing a page of a large file anew takes long: PDFium goes
// through all objects of the file.
func (d *Doc) copyPage(page int) (*Doc, error) {
	one, err := d.New()
	if err != nil {
		return nil, err
	}
	_, err = one.pdfium.FPDF_ImportPagesByIndex(&requests.FPDF_ImportPagesByIndex{
		Source: d.ref, Destination: one.ref, PageIndices: []int{page},
	})
	if err != nil {
		return nil, damaged("copy a page", err)
	}
	one.pages = 1
	return one, nil
}

// removeText removes what it can of the spans from the only page of d. removed is false if the page was not
// changed or looks different afterwards, and then d is of no use.
func (d *Doc) removeText(spans []Span, areas []Box) (covers []Box, removed bool, err error) {
	before, text, err := d.look()
	if err != nil {
		return nil, false, err
	}
	var gone []rune // the characters of the objects that go
	err = d.onLoadedPage(0, func(page requests.Page) error {
		var goners []references.FPDF_PAGEOBJECT
		goners, covers, gone, err = d.textObjects(page, spans)
		if err != nil || len(goners) == 0 {
			return err
		}
		removed = true
		return d.remove(page, goners)
	})
	if err != nil || !removed {
		return nil, false, err
	}
	// The page is read again: a loaded one shows what it had, not what its new content has.
	after, left, err := d.look()
	if err != nil {
		return nil, false, err
	}
	return covers, looksSame(before, after, areas) && sameLetters(text, left, gone), nil
}

// remove takes the objects from the page and writes its content.
func (d *Doc) remove(page requests.Page, objects []references.FPDF_PAGEOBJECT) error {
	for _, object := range objects {
		if _, err := d.pdfium.FPDFPage_RemoveObject(&requests.FPDFPage_RemoveObject{Page: page, PageObject: object}); err != nil {
			return damaged("remove a text", err)
		}
		if _, err := d.pdfium.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: object}); err != nil {
			return damaged("remove a text", err)
		}
	}
	if _, err := d.pdfium.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page}); err != nil {
		return damaged("write a page", err)
	}
	return nil
}

// place is how two handles of one object are told apart from those of others: PDFium gives a new handle at
// every call.
type place = responses.FPDFPageObj_GetBounds

// textObjects finds the text objects of the page that have only characters of the spans. Those inside a form
// object are not among them. covers are the places of the spans that have a character in another object, and
// gone are the characters of the objects in goners. Without budget for the objects every span is covered.
func (d *Doc) textObjects(page requests.Page, spans []Span) (goners []references.FPDF_PAGEOBJECT, covers []Box, gone []rune, err error) {
	count, err := d.pdfium.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return nil, nil, nil, damaged("count the objects of a page", err)
	}
	handles := count.Count // and one for every character of the spans
	for _, span := range spans {
		handles += span.To - span.From
	}
	if !d.spend(handles) {
		return nil, nil, nil, nil
	}
	loaded, err := d.pdfium.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: page})
	if err != nil {
		return nil, nil, nil, damaged("read the text of a page", err)
	}
	defer func() {
		_, _ = d.pdfium.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: loaded.TextPage})
	}()

	chars := map[place]int{} // of the spans, by their object
	type letter struct {
		at place
		r  rune
	}
	of := make([][]letter, len(spans))
	lost := make([]bool, len(spans)) // has a character of no object
	for i, span := range spans {
		for index := span.From; index < span.To; index++ {
			at, r, err := d.objectOf(loaded.TextPage, index)
			if err != nil {
				lost[i] = true
				continue
			}
			if r != 0 {
				chars[at]++
				of[i] = append(of[i], letter{at, r})
			}
		}
	}

	found := map[place][]references.FPDF_PAGEOBJECT{}
	shared := map[place]bool{}
	for i := range count.Count {
		object, at, own, err := d.textObject(page, i, loaded.TextPage, chars)
		if err != nil {
			return nil, nil, nil, damaged("read an object of a page", err)
		}
		if object == "" {
			continue
		}
		found[at] = append(found[at], object)
		shared[at] = shared[at] || own != chars[at]
	}
	removable := func(at place) bool { return len(found[at]) > 0 && !shared[at] }
	for at := range chars {
		if removable(at) {
			goners = append(goners, found[at]...)
		}
	}
	for i, span := range spans {
		for _, c := range of[i] {
			if removable(c.at) {
				gone = append(gone, c.r)
			} else {
				lost[i] = true
			}
		}
		if lost[i] {
			covers = append(covers, span.Area)
		}
	}
	return goners, covers, gone, nil
}

// objectOf is the character with its object. It is 0 for a space, which an object may have or not.
func (d *Doc) objectOf(text references.FPDF_TEXTPAGE, index int) (at place, r rune, err error) {
	code, err := d.pdfium.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: text, Index: index})
	if err != nil || unicode.IsSpace(rune(code.Unicode)) {
		return place{}, 0, err
	}
	object, err := d.pdfium.FPDFText_GetTextObject(&requests.FPDFText_GetTextObject{TextPage: text, Index: index})
	if err != nil {
		return place{}, 0, err
	}
	bounds, err := d.pdfium.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: object.TextObject})
	if err != nil {
		return place{}, 0, err
	}
	return *bounds, rune(code.Unicode), nil
}

// textObject is the object number index of the page, if it is a text at one of the places, with the number of
// its characters. Else the object is empty.
func (d *Doc) textObject(page requests.Page, index int, text references.FPDF_TEXTPAGE, places map[place]int) (object references.FPDF_PAGEOBJECT, at place, chars int, err error) {
	got, err := d.pdfium.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: index})
	if err != nil {
		return "", place{}, 0, err
	}
	kind, err := d.pdfium.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: got.PageObject})
	if err != nil || kind.Type != enums.FPDF_PAGEOBJ_TEXT {
		return "", place{}, 0, err
	}
	bounds, err := d.pdfium.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: got.PageObject})
	if err != nil {
		return "", place{}, 0, err
	}
	if _, wanted := places[*bounds]; !wanted {
		return "", place{}, 0, nil
	}
	own, err := d.pdfium.FPDFTextObj_GetText(&requests.FPDFTextObj_GetText{PageObject: got.PageObject, TextPage: text})
	if err != nil {
		return "", place{}, 0, nil //nolint:nilerr // a text without characters
	}
	for _, r := range own.Text {
		if r != 0 && !unicode.IsSpace(r) {
			chars++
		}
	}
	return got.PageObject, *bounds, chars, nil
}
