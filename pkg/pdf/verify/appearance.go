package verify

import (
	"errors"
	"runtime/debug"
	"slices"
	"time"

	"github.com/shurco/firmisto/pkg/pdf/engine"
)

// comparedDPI is enough to see every change: one letter changes the grey of some points at any size.
const comparedDPI = 72

// turn is how long pages are compared before the engine is free for others: a scan takes half a second
// for a page, and a file has hundreds.
const turn = 2 * time.Second

// looksSame lets PDFium draw all pages as they were signed and as they are now, without the fields of
// new signatures. The comparison before sees the file only with the eyes of one parser. PDFium has a
// parser of its own, so a file that means two things ends here, also in a way that nobody has thought of.
func (s *source) looksSame(e *engine.Engine, end int, before, after []drawnField) error {
	for page, left := 0, true; left; {
		err := s.show(e, func(now *engine.Doc) error {
			signed, err := now.Open(s.data[:end])
			if err != nil {
				return err
			}
			if signed.Pages() != now.Pages() {
				return errDoubt
			}
			if err := errors.Join(hide(signed, before), hide(now, after)); err != nil {
				return err
			}
			for began := time.Now(); page < now.Pages() && time.Since(began) < turn; page++ {
				if err := s.samePage(signed, now, page, after); err != nil {
					return err
				}
			}
			left = page < now.Pages()
			return nil
		})
		if isEngineLimit(err) {
			return ErrTooLarge
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// show gives the file to PDFium. That needs most of the memory of a server, so what is no longer used goes first.
func (s *source) show(e *engine.Engine, work func(*engine.Doc) error) error {
	debug.FreeOSMemory()
	return e.Do(s.ctx, s.data, work)
}

func (s *source) samePage(signed, now *engine.Doc, page int, after []drawnField) error {
	old, err := signed.Look(page, comparedDPI)
	if err != nil {
		return err
	}
	// A page without such a field looks the same for all signatures of the file.
	look, known := s.looks[page]
	if !known {
		if look, err = now.Look(page, comparedDPI); err != nil {
			return err
		}
		if !slices.ContainsFunc(after, func(f drawnField) bool { return f.page == page }) {
			s.looks[page] = look
		}
	}
	if old != look {
		return errDoubt
	}
	return nil
}

func isEngineLimit(err error) bool {
	return errors.Is(err, engine.ErrTooLarge) || errors.Is(err, engine.ErrTooManyPages) || errors.Is(err, engine.ErrTimeout)
}

// isFault tells whether an error of unchanged is about the file. Any other one is no result.
func isFault(err error) bool {
	return errors.Is(err, errDoubt) || errors.Is(err, engine.ErrDamaged) || errors.Is(err, engine.ErrEncrypted)
}

// hide leaves the fields without a size: they must not draw anything.
func hide(doc *engine.Doc, fields []drawnField) error {
	for _, field := range fields {
		if field.empty {
			continue
		}
		if err := doc.Hide(field.page, field.index); err != nil {
			return err
		}
	}
	return nil
}
