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
		if u.reader, err = s.open(u.end); err != nil {
			return nil, errDoubt
		}
		u.scanner = scanner{data: s.data[:u.end]}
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
	scanner
	start, end     int
	before, reader *pdf.Reader // of the file up to start and up to end
	table          table
}

func (u *update) check() error {
	place := u.reader.XrefInformation.StartPos
	size, before := u.reader.Trailer().Key("Size").Int64(), u.before.Trailer().Key("Size").Int64()
	if place < int64(u.start) || place >= int64(u.end) || size < before || size <= 0 || size > maxReferences {
		return errDoubt
	}
	u.size = int(size)

	read := u.readTable
	if u.reader.XrefInformation.Type == "stream" {
		read = u.readStream
	}
	u.pos = int(place)
	u.space() // some programs point at the line before
	first := u.pos
	if err := read(); err != nil {
		return err
	}
	if err := u.checkEnd(place); err != nil {
		return err
	}
	if err := u.checkObjects(first); err != nil {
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

var tableEnd = regexp.MustCompile(`^startxref[\x00\s]+(\d+)[\x00\s]+%%EOF$`)

func (u *update) checkEnd(table int64) error {
	if err := u.filler(); err != nil {
		return err
	}
	found, err := u.match(tableEnd)
	if err != nil || string(found[0]) != strconv.FormatInt(table, 10) {
		return errDoubt
	}
	return nil
}

// checkObjects tells whether the listed objects are all that lies between the start of the update and
// its table.
func (u *update) checkObjects(table int) error {
	numbers := map[uint32]bool{}
	streams := map[uint32][]listedObject{}
	var written []listedObject
	for _, object := range u.table.listed {
		if numbers[object.number] {
			return errDoubt
		}
		numbers[object.number] = true
		if old, err := u.before.GetObject(object.number); err == nil && old.Key("Type").Name() == "ObjStm" {
			return errDoubt // the old table would find other objects in it
		}
		if object.stream > 0 {
			streams[object.stream] = append(streams[object.stream], object)
		} else if object.number != u.table.id || !u.isAt(object, table) {
			written = append(written, object)
		}
	}
	slices.SortFunc(written, func(a, b listedObject) int { return a.offset - b.offset })

	u.pos = u.start
	for _, object := range written {
		if err := u.filler(); err != nil {
			return err
		}
		if !u.isAt(object, u.pos) {
			return errDoubt // in the signed bytes, inside of another object, or behind something that is not listed
		}
		found, err := u.object()
		if err != nil || found.number != object.number {
			return errDoubt
		}
		if u.isObjectStream(found) {
			if err := u.checkMembers(found, streams[object.number]); err != nil {
				return err
			}
			delete(streams, object.number)
		}
	}
	if err := u.filler(); err != nil || u.pos != table || len(streams) > 0 {
		return errDoubt
	}
	return nil
}

// isAt tells whether an entry points at the place, or at the spaces before it.
func (u *update) isAt(object listedObject, place int) bool {
	if object.offset < u.start || object.offset > place {
		return false
	}
	s := scanner{data: u.data, pos: object.offset}
	s.space()
	return s.pos == place
}

var (
	streamStart = regexp.MustCompile(`^stream\r?\n`)
	streamEnd   = regexp.MustCompile(`^(?:\r\n|\n|\r)?endstream`) // where other programs look for it
)

// writtenObject is an object as it lies in the file.
type writtenObject struct {
	number  uint32
	entries map[string]node // of its dictionary
	content int             // where its stream begins, or 0
}

// object reads an object and skips its stream.
func (u *update) object() (writtenObject, error) {
	number, err := u.header()
	if err != nil {
		return writtenObject{}, err
	}
	value, err := u.value()
	if err != nil {
		return writtenObject{}, err
	}
	found := writtenObject{number: number, entries: value.entries}
	u.space()
	if _, err := u.match(streamStart); err == nil {
		length, ok := u.integer(value.entries["Length"])
		if !ok {
			// A number of its own, for a program that did not know the length when it began.
			object, err := u.reader.GetObject(number)
			if err != nil || object.Kind() != pdf.Stream || object.Key("Length").Kind() != pdf.Integer {
				return writtenObject{}, errDoubt
			}
			length = int(object.Key("Length").Int64())
		}
		if length < 0 || length > u.end-u.pos {
			return writtenObject{}, errDoubt
		}
		found.content = u.pos
		u.pos += length
		if _, err := u.match(streamEnd); err != nil {
			return writtenObject{}, err
		}
	}
	return found, u.word("endobj")
}

func (u *update) isObjectStream(object writtenObject) bool {
	kind, err := (&scanner{data: u.data, pos: object.entries["Type"].start}).name()
	return object.content > 0 && err == nil && kind == "ObjStm"
}

// checkMembers reads the objects in an object stream like those outside of it. The stream holds what the
// table says and nothing else: some programs look in it for more.
func (u *update) checkMembers(stream writtenObject, listed []listedObject) error {
	content, err := u.unpackStrictly(stream.entries, stream.content, objectStreamKeys)
	if err != nil {
		return err
	}
	members, err := u.packedObjects(stream.entries, content)
	if err != nil || len(members) == 0 || len(members) != len(listed) || !u.isNew(stream.number) {
		return errDoubt
	}
	for _, object := range listed { // checkObjects has seen that no number is there twice
		if object.index < 0 || object.index >= len(members) || members[object.index].number != object.number {
			return errDoubt
		}
	}
	s := scanner{data: content, pos: members[0].start, size: u.size}
	for _, member := range members {
		if s.space(); s.pos != member.start {
			return errDoubt
		}
		if _, err := s.value(); err != nil {
			return err
		}
	}
	if s.space(); s.pos != len(content) {
		return errDoubt
	}
	u.references = append(u.references, s.references...)
	return nil
}
