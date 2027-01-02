package audit

import (
	"bytes"
	"fmt"
	"image"

	"github.com/shurco/firmisto/pkg/pdf/picture"
)

// The signers stand on lines of ink across the page, two on a line. Somebody whose facts do not fit into half of the
// width gets a line alone.
const (
	columnGap   = 27.0
	half        = (width - columnGap) / 2
	inkWidth    = 3.0
	nameAbove   = 6.0  // between the ink and the name
	factsAbove  = 4.0  // between the name and the facts
	signerBelow = 16.0 // between two lines
	shortRow    = 2    // lines: a fact that needs more does not fit into half of the width
)

// block is one person on a line: the picture on the ink, the name and the facts below it.
type block struct {
	signature []byte
	pictureX  float64
	name      row
	facts     []row
	number    []row // beside the facts, under the picture, when the block has the whole width
}

func (b block) height() float64 {
	return pictureHeight + nameAbove + max(b.name.height()+factsAbove+heightOf(b.facts), heightOf(b.number))
}

func (b block) short() bool {
	for _, r := range append([]row{b.name}, b.facts...) {
		if r.count() > shortRow {
			return false
		}
	}
	return true
}

func (s *sheet) writeSigners(in Input) error {
	s.y += signerBelow
	var line []block
	flush := func() error {
		if len(line) == 0 {
			return nil
		}
		err := s.writeLine(line, inkOf(in.Brand))
		line = line[:0]
		return err
	}
	for _, signer := range in.Signers {
		x := margin + float64(len(line))*(half+columnGap)
		b, err := s.layBlock(x, signer, false)
		if err != nil {
			return err
		}
		if b.short() {
			if line = append(line, b); len(line) == 2 {
				if err := flush(); err != nil {
					return err
				}
			}
			continue
		}
		if err := flush(); err != nil {
			return err
		}
		if b, err = s.layBlock(margin, signer, true); err != nil {
			return err
		}
		if err := s.writeLine([]block{b}, inkOf(in.Brand)); err != nil {
			return err
		}
	}
	return flush()
}

// layBlock lays out a person in half of the width from x, or in the whole width.
func (s *sheet) layBlock(x float64, signer Signer, whole bool) (block, error) {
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
	for _, file := range signer.Files {
		facts = append(facts, [2]string{textFile, file.Name}, [2]string{textFileHash, hashText(file.SHA256)})
	}
	total := half
	b := block{signature: signer.Signature, pictureX: x}
	if whole {
		total = width - pictureWidth - gap
		b.pictureX = x + total + gap
		if signer.SignatureID != "" {
			for _, c := range []column{{face: plain, tone: inkLight, text: textSignatureID}, {face: strong, tone: ink, text: signer.SignatureID}} {
				c.x, c.width = b.pictureX, pictureWidth
				r, err := s.lay(textSize, c)
				if err != nil {
					return block{}, err
				}
				b.number = append(b.number, r)
			}
		}
	} else if signer.SignatureID != "" {
		facts = append(facts, [2]string{textSignatureID, signer.SignatureID})
	}

	var err error
	if b.name, err = s.lay(nameSize, column{x: x, width: total, face: display, tone: ink, text: orUnknown(signer.Name)}); err != nil {
		return block{}, err
	}
	b.facts, err = s.facts(x, total, labelWidth, facts)
	return b, err
}

// writeLine draws the people of one line of ink in this color. They stay on one page.
func (s *sheet) writeLine(line []block, color tone) error {
	height, name := 0.0, 0.0
	for _, b := range line {
		height, name = max(height, b.height()), max(name, b.name.height())
	}
	if err := s.keep(height); err != nil {
		return err
	}
	inkY := s.y + pictureHeight
	for _, b := range line {
		if len(b.signature) == 0 {
			continue
		}
		if err := s.drawSignature(b.signature, b.pictureX, inkY); err != nil {
			return err
		}
	}
	s.drawLine(0, pageWidth, inkY, stroke{inkWidth, color}) // above the pictures, which may have a white ground

	end := 0.0
	below := func(top float64, rows []row) error {
		s.y = top
		if err := s.writeRows(rows); err != nil {
			return err
		}
		end = max(end, s.y)
		return nil
	}
	for _, b := range line {
		// The number is first: only the texts after it can be higher than a page and go on on the next one.
		if err := below(inkY+nameAbove, b.number); err != nil {
			return err
		}
		if err := below(inkY+nameAbove, []row{b.name}); err != nil {
			return err
		}
		if err := below(inkY+nameAbove+name+factsAbove, b.facts); err != nil {
			return err
		}
	}
	s.y = end + signerBelow
	return nil
}

// drawSignature puts the picture on the ink: its lower side is the line.
func (s *sheet) drawSignature(data []byte, x, inkY float64) error {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("read the signature: %w", err)
	}
	w, h := fit(float64(config.Width), float64(config.Height), pictureWidth, pictureHeight)
	return picture.Draw(s.GoPdf, data, x, inkY-h, w, h, nil)
}

// fit is the size of a picture as large as it can be in a place, with its own proportions.
func fit(w, h, placeW, placeH float64) (float64, float64) {
	scale := min(placeW/w, placeH/h)
	return w * scale, h * scale
}
