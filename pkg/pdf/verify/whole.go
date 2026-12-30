package verify

import (
	"bytes"
	"strconv"
)

// whole is what the check of the whole file has found.
type whole struct {
	length int      // that a linearized file says it has, or 0
	behind []uint32 // the objects that hidden ones refer to
}

// walk goes over the bytes of a file, from the first to the last.
type walk struct {
	*chain
	whole
	mark     int // the place of the last end mark
	numbered int // objects, with the tables that are one
	trailers int // of the other tables
}

// checkWhole tells whether every program finds the same objects in the file.
//
// A signature proves that nobody changed the bytes, not that they mean one thing. Who prepares a file can
// put a second table into it, or a second object with the same number. A program that begins to read
// elsewhere, or that searches the file for objects, then shows something else than the signer saw. So
// everything has to be known from the last table on: all bytes of the file are tables of one chain, objects
// that they list, and spaces. Then there is nothing else to find, wherever a program looks.
func (s *source) checkWhole() (*whole, error) {
	if s.whole == nil && s.unsound == nil {
		s.whole, s.unsound = s.readWhole()
	}
	return s.whole, s.unsound
}

func (s *source) readWhole() (*whole, error) {
	file, err := s.revision(len(s.data))
	if err != nil {
		return nil, err
	}
	chain, err := readChain(file)
	if err != nil {
		return nil, err
	}
	w := walk{chain: chain}
	w.pos = 0
	ended, first, listed := false, true, len(w.tables)+len(w.objects)
	for w.space(); w.pos < len(w.data); w.space() {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		end, isTable := w.tables[w.pos]
		ended = bytes.HasPrefix(w.rest(), []byte("startxref"))
		switch {
		case ended:
			err = w.checkEnd()
		case isTable && bytes.HasPrefix(w.rest(), []byte("xref")):
			w.pos = end
			w.trailers++
		case isTable:
			w.pos = end
			w.numbered++
		default:
			w.numbered++
			var object writtenObject
			if object, err = w.nextObject(); err == nil && first {
				first, err = false, w.readLength(object)
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if !ended || w.trailers+w.numbered < listed || len(w.members) > 0 {
		return nil, errDoubt
	}
	return &w.whole, w.checkSearch()
}

// checkEnd reads the end of a revision. The first one of a linearized file has 0 for its table.
func (w *walk) checkEnd() error {
	w.mark = w.pos
	found, err := w.match(tableEnd)
	if err != nil {
		return err
	}
	place, err := strconv.Atoi(string(found[0]))
	if err != nil || place >= len(w.data) || place > 0 && w.tables[w.startNear(place)] == 0 {
		return errDoubt
	}
	return nil
}

// readLength looks at the first object, which tells whether the file is linearized (ISO 32000-1, annex F).
func (w *walk) readLength(first writtenObject) error {
	if _, ok := first.entries["Linearized"]; !ok {
		return nil
	}
	length, ok := w.integer(first.entries["L"])
	if !ok {
		return errDoubt
	}
	w.length = length
	return nil
}

// nextObject reads the object at this place, which has to be the next one that is listed.
func (w *walk) nextObject() (writtenObject, error) {
	if len(w.objects) == 0 || w.objects[0].offset != w.pos {
		return writtenObject{}, errDoubt
	}
	object := w.objects[0]
	w.objects = w.objects[1:]
	w.references = w.references[:0]
	written, err := w.object()
	if err != nil {
		return writtenObject{}, err
	}
	if written.number != object.number {
		return writtenObject{}, errDoubt
	}
	if w.isStream(written, "XRef") {
		return writtenObject{}, errDoubt // a table that no other one leads to
	}
	if w.current[object.number] != object {
		return written, nil // nothing leads to it any more
	}
	if w.hidden[object.number] && !w.isStream(written, "ObjStm") {
		return writtenObject{}, errDoubt
	}
	if members := w.members[object.number]; len(members) > 0 {
		if err := w.checkMembers(written, members); err != nil {
			return writtenObject{}, err
		}
		delete(w.members, object.number)
	}
	// A program that skips free entries would find the old object. Some programs search the file if there is
	// nothing, or leave out more than that.
	for _, number := range w.references {
		if target, found := w.current[number]; !found || target.free {
			return writtenObject{}, errDoubt
		}
	}
	return written, nil
}

// checkMembers wants the listed objects in the stream. It can have more, which had a newer version since.
func (w *walk) checkMembers(stream writtenObject, listed []listedObject) error {
	if !w.isStream(stream, "ObjStm") {
		return errDoubt
	}
	members, err := w.packed(stream)
	if err != nil {
		return err
	}
	hidden := false
	for _, object := range listed {
		if !object.isIn(members) {
			return errDoubt
		}
		hidden = hidden || w.hidden[object.number]
	}
	if hidden {
		w.behind = append(w.behind, w.references...)
	}
	return nil
}
