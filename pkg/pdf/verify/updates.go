package verify

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"

	"github.com/digitorus/pdf"
)

// checkUpdates tells whether the bytes from end on are complete incremental updates (ISO 32000-1,
// 7.5.6) and nothing else, and returns the numbers of the objects that they write. It says nothing
// about what these change.
//
// The comparison of the revisions sees the file with the eyes of one parser. Here is what makes other
// programs see something else, and what makes them search the file for objects by themselves: an object
// that no table lists, two tables, a freed object, a table that points into the signed bytes, a length
// that is not true, a key that a dictionary has twice, a number that does not fit into 32 bits, a
// stream that can be unpacked in two ways, an object stream with the number of an old one.
func (s *source) checkUpdates(end int) (map[uint32]bool, error) {
	before, err := s.open(end)
	if err != nil {
		return nil, errDoubt
	}
	written := map[uint32]bool{}
	start := end
	for range maxRevisions {
		rest := s.data[start:]
		if len(bytes.TrimRight(rest, "\r\n")) == 0 && len(rest) <= 2 {
			return written, nil // the end of the last line
		}
		length := bytes.Index(rest, endOfFile)
		if length < 0 {
			return nil, errDoubt
		}
		u := update{start: start, end: start + length + len(endOfFile), before: before}
		if u.revision, err = s.revision(u.end); err != nil {
			return nil, err
		}
		if err := u.check(); err != nil {
			return nil, err
		}
		for _, object := range u.table.listed {
			written[object.number] = true
		}
		before, start = u.reader, u.end
	}
	return nil, errDoubt
}

// update is one incremental update: objects, their cross-reference table, a trailer.
type update struct {
	revision
	start, end int
	before     *pdf.Reader // of the file up to start
}

func (u *update) check() error {
	place := u.reader.XrefInformation.StartPos
	if place < int64(u.start) || place >= int64(u.end) || int64(u.size) < u.before.Trailer().Key("Size").Int64() {
		return errDoubt
	}
	if err := u.readTable(int(place)); err != nil {
		return err
	}
	// pdfsign copies the entry about a second table. A new one is a doubt.
	if int64(u.table.second) != u.before.Trailer().Key("XRefStm").Int64() {
		return errDoubt
	}
	// A table that is a stream has a number of its own, so that no older reference leads to it.
	if !u.isNewest() || int64(u.table.previous) != u.before.XrefInformation.StartPos || u.table.id != 0 && !u.isNew(u.table.id) {
		return errDoubt
	}
	if err := u.checkEnd(place); err != nil {
		return err
	}
	if err := u.checkObjects(); err != nil {
		return err
	}
	return u.checkReferences()
}

// isNew tells whether nothing in the file before could mean this object.
func (u *update) isNew(number uint32) bool {
	return int64(number) >= u.before.Trailer().Key("Size").Int64()
}

// checkReferences wants an object behind every reference. One that leads to nothing today could show
// something after the next update, or in a program that looks for the object by itself.
func (u *update) checkReferences() error {
	for _, number := range u.references {
		if object, err := u.reader.GetObject(number); err != nil || object.Err() != nil {
			return errDoubt
		}
	}
	return nil
}

var tableEnd = regexp.MustCompile(`^startxref[\x00\s]+(\d+)[\x00\s]+%%EOF`)

func (u *update) checkEnd(place int64) error {
	u.space()
	found, err := u.match(tableEnd)
	if err != nil || u.pos != u.end || string(found[0]) != strconv.FormatInt(place, 10) {
		return errDoubt
	}
	return nil
}

// checkObjects tells whether the listed objects are all that lies between the start of the update and
// its table.
func (u *update) checkObjects() error {
	numbers := map[uint32]bool{}
	streams := map[uint32][]listedObject{}
	var written []listedObject
	for _, object := range u.table.listed {
		// A freed object is gone only for some programs. A reference with another generation leads
		// somewhere in one program only.
		if numbers[object.number] || object.free || object.generation != 0 {
			return errDoubt
		}
		numbers[object.number] = true
		if old, err := u.before.GetObject(object.number); err == nil && old.Key("Type").Name() == "ObjStm" {
			return errDoubt // the old table would find other objects in it
		}
		if object.stream > 0 {
			streams[object.stream] = append(streams[object.stream], object)
		} else if object.number != u.table.id || !u.isAt(object, u.table.start) {
			written = append(written, object)
		}
	}
	slices.SortFunc(written, func(a, b listedObject) int { return a.offset - b.offset })

	u.pos = u.start
	for _, object := range written {
		if u.space(); !u.isAt(object, u.pos) {
			return errDoubt // in the signed bytes, inside of another object, or behind something that is not listed
		}
		found, err := u.object()
		if err != nil || found.number != object.number {
			return errDoubt
		}
		if u.isStream(found, "ObjStm") {
			if err := u.checkMembers(found, streams[object.number]); err != nil {
				return err
			}
			delete(streams, object.number)
		}
	}
	if u.space(); u.pos != u.table.start || len(streams) > 0 {
		return errDoubt
	}
	return nil
}

// isAt tells whether an entry points at the place, or at the spaces before it.
func (u *update) isAt(object listedObject, place int) bool {
	if object.offset < u.start || object.offset > place {
		return false
	}
	return u.startNear(object.offset) == place
}

// checkMembers tells whether an object stream holds what the table says and nothing else: some programs
// look in it for more.
func (u *update) checkMembers(stream writtenObject, listed []listedObject) error {
	members, err := u.packed(stream)
	if err != nil || len(members) == 0 || len(members) != len(listed) || !u.isNew(stream.number) {
		return errDoubt
	}
	for _, object := range listed { // checkObjects has seen that no number is there twice
		if !object.isIn(members) {
			return errDoubt
		}
	}
	return nil
}
