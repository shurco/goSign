// Package audit makes the page of signatures: who signed the document, when and from where, and every step of it.
package audit

import (
	"fmt"
	"strconv"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/shurco/firmisto/pkg/pdf/picture"
)

// Brand is how the organization shows itself at the top of the page and on the lines of ink.
type Brand struct {
	Name  string
	Color string // #rrggbb, empty for ink
	Logo  []byte // PNG or JPEG, empty if there is none
}

// Input is what the page prints. It prints nothing else, so everything here has to be checked before.
type Input struct {
	Brand             Brand
	Title, DocumentID string
	FormSHA256        string // of the form that was sent, in hex
	Signers           []Signer
	Events            []Event
	Completed         Event  // document.completed: its number and hash fix the journal up to this event
	VerifyURL         string // where a reader can check the document, never a link of a signer
}

// Signer is one person with what the journal knows about the signature.
type Signer struct {
	Name, Email, Role          string
	SentAt, OpenedAt, SignedAt time.Time
	IP, Location               string
	Consent                    string // how the person agreed, and the version of the text
	Signature                  []byte // PNG or JPEG, empty if there is none
	SignatureID                string
	Files                      []File // that the person has attached
}

// File is an attached file. It is not inside the PDF, the hash tells it apart. The hash is in hex.
type File struct{ Name, SHA256 string }

// Event is one line of the journal. The hash is in hex.
type Event struct {
	Seq           int
	Type, Who, IP string
	System        bool // the system made it, not a person: its line names nobody
	At            time.Time
	Hash          string
}

// Sizes in points.
const (
	titleSize   = 50
	headingSize = 22
	nameSize    = 25
	textSize    = 8.5

	labelWidth    = 72  // of a signer, in half of the width
	wideLabel     = 100 // of the document and of its end
	pictureWidth  = 150
	pictureHeight = 66
	qrWidth       = 90
	gap           = 9
)

// qrPixels is the side of the picture of the QR code.
const qrPixels = 256

// Render returns the page of signatures, one file for each sheet of paper. page.Append joins them with the document.
// They are not one file, because PDFium would copy the pictures of all signers into every sheet.
func Render(in Input) ([][]byte, error) {
	s := new(sheet)
	if err := s.newPage(); err != nil {
		return nil, fmt.Errorf("audit: %w", err)
	}
	for _, write := range []func(Input) error{s.writeDocument, s.writeSigners, s.writeEvents, s.writeCompleted} {
		if err := write(in); err != nil {
			return nil, fmt.Errorf("audit: %w", err)
		}
	}
	if err := s.finish(); err != nil {
		return nil, fmt.Errorf("audit: %w", err)
	}
	return s.pages, nil
}

func (s *sheet) writeDocument(in Input) error {
	if err := s.writeBrand(in.Brand); err != nil {
		return err
	}
	if err := s.writeText(titleSize, display, textTitle); err != nil {
		return err
	}
	s.y += gap
	rows, err := s.facts(margin, width, wideLabel, [][2]string{
		{textDocument, in.Title}, {textDocumentID, in.DocumentID}, {textFormHash, hashText(in.FormSHA256)},
	})
	if err != nil {
		return err
	}
	return s.writeRows(rows)
}

func (s *sheet) writeEvents(in Input) error {
	// The columns fill the width of the page.
	line := func(f face, below stroke, texts ...string) (row, error) {
		columns := []column{
			{x: margin, width: 25}, {x: margin + 30, width: 112}, {x: margin + 146, width: 115},
			{x: margin + 265, width: 150}, {x: margin + 420, width: width - 420},
		}
		for i := range columns {
			columns[i].face, columns[i].tone, columns[i].text = f, ink, texts[i]
		}
		r, err := s.lay(textSize, columns...)
		r.below = below
		return r, err
	}
	if err := s.writeHeading(textEvents); err != nil {
		return err
	}
	header, err := line(strong, stroke{1.5, ink}, textNumber, textTime, textEvent, textWho, textIP)
	if err != nil {
		return err
	}
	if err := s.write(header); err != nil {
		return err
	}
	s.header = &header
	defer func() { s.header = nil }()
	for _, e := range in.Events {
		who := e.Who
		if !e.System {
			who = orUnknown(who)
		}
		r, err := line(plain, stroke{0.75, inkPale}, strconv.Itoa(e.Seq), timeText(e.At), eventText(e.Type), who, e.IP)
		if err != nil {
			return err
		}
		if err := s.write(r); err != nil {
			return err
		}
	}
	return nil
}

func (s *sheet) writeCompleted(in Input) error {
	const left = width - qrWidth - gap
	rows, err := s.facts(margin, left, wideLabel, [][2]string{
		{textEventNumber, strconv.Itoa(in.Completed.Seq)},
		{textTime, timeText(in.Completed.At)},
		{textEventHash, hashText(in.Completed.Hash)},
		{textVerify, in.VerifyURL},
	})
	if err != nil {
		return err
	}
	code, err := qrcode.Encode(in.VerifyURL, qrcode.Medium, qrPixels)
	if err != nil {
		return fmt.Errorf("make the QR code: %w", err)
	}

	if err := s.keep(headingBlock + max(heightOf(rows), qrWidth)); err != nil {
		return err
	}
	if err := s.writeHeading(textCompleted); err != nil {
		return err
	}
	if err := picture.Draw(s.GoPdf, code, margin+left+gap, s.y, qrWidth, qrWidth, nil); err != nil {
		return err
	}
	top := s.y
	if err := s.writeRows(rows); err != nil {
		return err
	}
	s.y = max(s.y, top+qrWidth) + gap // below the QR code too
	return s.writeText(textSize, plain, textVia)
}

// facts lays out lines of a label and a value in the width from x.
func (s *sheet) facts(x, total, label float64, facts [][2]string) ([]row, error) {
	rows := make([]row, len(facts))
	for i, fact := range facts {
		var err error
		rows[i], err = s.lay(textSize,
			column{x: x, width: label, face: plain, tone: inkLight, text: fact[0]},
			column{x: x + label + gap, width: total - label - gap, face: strong, tone: ink, text: fact[1]})
		if err != nil {
			return nil, err
		}
	}
	return rows, nil
}
