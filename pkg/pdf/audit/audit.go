// Package audit makes the page of signatures: who signed the document, when and from where, and every step of it.
package audit

import (
	"fmt"
	"strconv"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/shurco/gosign/pkg/pdf/font"
	"github.com/shurco/gosign/pkg/pdf/picture"
)

// Input is what the page prints. It prints nothing else, so everything here has to be checked before.
type Input struct {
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
}

// Event is one line of the journal. The hash is in hex.
type Event struct {
	Seq           int
	Type, Who, IP string
	At            time.Time
	Hash          string
}

// Sizes in points.
const (
	titleSize   = 16
	headingSize = 11
	textSize    = 8

	labelWidth    = 80
	pictureWidth  = 150
	pictureHeight = 60
	qrWidth       = 90
	gap           = 10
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
	if err := s.writeText(titleSize, font.Bold, textTitle); err != nil {
		return err
	}
	s.y += gap
	rows, err := s.facts(width, [][2]string{
		{textDocument, in.Title}, {textDocumentID, in.DocumentID}, {textFormHash, hashText(in.FormSHA256)},
	})
	if err != nil {
		return err
	}
	return s.writeRows(rows)
}

func (s *sheet) writeSigners(in Input) error {
	if err := s.writeHeading(textSigners); err != nil {
		return err
	}
	for _, signer := range in.Signers {
		if err := s.writeSigner(signer); err != nil {
			return err
		}
	}
	return nil
}

// writeSigner puts the picture on the right and the facts on the left. The block stays on one page.
func (s *sheet) writeSigner(signer Signer) error {
	facts := [][2]string{}
	if signer.Email != "" {
		facts = append(facts, [2]string{textEmail, signer.Email})
	}
	facts = append(facts,
		[2]string{textRole, orUnknown(signer.Role)},
		[2]string{textSent, timeText(signer.SentAt)},
		[2]string{textOpened, timeText(signer.OpenedAt)},
		[2]string{textSigned, timeText(signer.SignedAt)},
		[2]string{textIP, orUnknown(signer.IP)},
		[2]string{textPlace, orUnknown(signer.Location)},
		[2]string{textConsent, orUnknown(signer.Consent)},
	)
	const left = width - pictureWidth - gap
	name, err := s.lay(headingSize, column{margin, left, font.Bold, orUnknown(signer.Name)})
	if err != nil {
		return err
	}
	rows, err := s.facts(left, facts)
	if err != nil {
		return err
	}
	rows = append([]row{name}, rows...)

	const pictureBlock = pictureHeight + textSize*font.LineHeight // with the number below
	if err := s.keep(max(heightOf(rows), pictureBlock) + gap); err != nil {
		return err
	}
	top := s.y
	const x = margin + left + gap
	if len(signer.Signature) > 0 {
		if err := picture.Draw(s.GoPdf, signer.Signature, x, top, pictureWidth, pictureHeight, nil); err != nil {
			return err
		}
	}
	if signer.SignatureID != "" {
		number, err := s.lay(textSize, column{x, pictureWidth, font.Regular, signer.SignatureID})
		if err != nil {
			return err
		}
		s.y = top + pictureHeight
		if err := s.write(number); err != nil {
			return err
		}
		s.y = top
	}
	if err := s.writeRows(rows); err != nil {
		return err
	}
	s.y = max(s.y, top+pictureBlock)
	s.drawRule()
	return nil
}

func (s *sheet) writeEvents(in Input) error {
	// The columns fill the width of the page.
	line := func(style, number, at, event, who, ip string) (row, error) {
		return s.lay(textSize,
			column{margin, 25, style, number}, column{margin + 30, 100, style, at}, column{margin + 135, 125, style, event},
			column{margin + 265, 150, style, who}, column{margin + 420, width - 420, style, ip})
	}
	if err := s.writeHeading(textEvents); err != nil {
		return err
	}
	header, err := line(font.Bold, textNumber, textTime, textEvent, textWho, textIP)
	if err != nil {
		return err
	}
	if err := s.write(header); err != nil {
		return err
	}
	s.header = &header
	defer func() { s.header = nil }()
	for _, e := range in.Events {
		r, err := line(font.Regular, strconv.Itoa(e.Seq), timeText(e.At), eventText(e.Type), orUnknown(e.Who), e.IP)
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
	rows, err := s.facts(left, [][2]string{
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
	return s.writeRows(rows)
}

// facts lays out lines of a label and a value.
func (s *sheet) facts(total float64, facts [][2]string) ([]row, error) {
	rows := make([]row, len(facts))
	for i, fact := range facts {
		var err error
		rows[i], err = s.lay(textSize,
			column{margin, labelWidth, font.Regular, fact[0]},
			column{margin + labelWidth + gap, total - labelWidth - gap, font.Regular, fact[1]})
		if err != nil {
			return nil, err
		}
	}
	return rows, nil
}
