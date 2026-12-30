package verify

import (
	"bytes"
	"io"
	"regexp"
	"slices"
	"strconv"

	"github.com/digitorus/pdf"
)

// maxUnpacked is how much one object stream of an update may unpack to.
const maxUnpacked = 64 << 20

// checkUpdates tells whether the bytes from end on are complete incremental updates (ISO 32000-1,
// 7.5.6) and nothing else. It says nothing about what they change.
//
// The comparison of the revisions sees the file with the eyes of one parser. Here is what makes other
// programs see something else, and what makes them search the file for objects by themselves: an object
// that no table lists, two tables, a freed object, a table that points into the signed bytes, a length
// that is not true, a key that a dictionary has twice.
func (s *source) checkUpdates(end int) error {
	before, err := s.open(end)
	if err != nil {
		return errDoubt
	}
	start := end
	for range maxRevisions {
		rest := s.data[start:]
		if len(bytes.TrimRight(rest, "\r\n")) == 0 && len(rest) <= 2 {
			return nil // the end of the last line
		}
		length := bytes.Index(rest, endOfFile)
		if length < 0 {
			return errDoubt
		}
		u := update{start: start, end: start + length + len(endOfFile)}
		if u.reader, err = s.open(u.end); err != nil {
			return errDoubt
		}
		u.scanner = scanner{data: s.data[:u.end]}
		if err := u.check(before); err != nil {
			return err
		}
		before, start = u.reader, u.end
	}
	return errDoubt
}

// update is one incremental update: objects, their cross-reference table, a trailer.
type update struct {
	scanner
	start, end int
	reader     *pdf.Reader // of the file up to end
	listed     []listedObject
	tableID    uint32 // the number of a table that is a stream: it may list itself
}

func (u *update) check(before *pdf.Reader) error {
	trailer := u.reader.Trailer()
	table := u.reader.XrefInformation.StartPos
	previous := trailer.Key("Prev")
	if table < int64(u.start) || table >= int64(u.end) ||
		previous.Kind() != pdf.Integer || previous.Int64() != before.XrefInformation.StartPos ||
		!trailer.Key("XRefStm").IsNull() || trailer.Key("Size").Int64() < before.Trailer().Key("Size").Int64() {
		return errDoubt
	}

	read := u.readTable
	if u.reader.XrefInformation.Type == "stream" {
		read = u.readStream
	}
	u.pos = int(table)
	u.space() // some programs point at the line before
	first := u.pos
	if err := read(); err != nil {
		return err
	}
	if err := u.checkEnd(table); err != nil {
		return err
	}
	return u.checkObjects(first)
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
	for _, object := range u.listed {
		if numbers[object.number] {
			return errDoubt
		}
		numbers[object.number] = true
		if object.stream > 0 {
			streams[object.stream] = append(streams[object.stream], object)
		} else if object.number != u.tableID || !u.isAt(object, table) {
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
		if id, err := u.object(); err != nil || id != object.number {
			return errDoubt
		}
		if members, ok := streams[object.number]; ok {
			if err := u.checkMembers(object.number, members); err != nil {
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

// object skips an object with its stream and returns its number.
func (u *update) object() (uint32, error) {
	id, err := u.header()
	if err != nil {
		return 0, err
	}
	content, err := u.value()
	if err != nil {
		return 0, err
	}
	u.space()
	if _, err := u.match(streamStart); err == nil {
		value, err := u.reader.GetObject(id)
		if int64(u.pos) > u.reader.XrefInformation.StartPos { // the table itself, which nothing has to list
			value, err = u.reader.Trailer(), nil
		}
		length := value.Key("Length").Int64()
		if err != nil || content.entries == nil || value.Kind() != pdf.Stream || length < 0 || length > int64(u.end-u.pos) {
			return 0, errDoubt
		}
		u.pos += int(length)
		if _, err := u.match(streamEnd); err != nil {
			return 0, err
		}
	}
	return id, u.word("endobj")
}

// checkMembers reads the objects in an object stream like those outside of it.
func (u *update) checkMembers(id uint32, members []listedObject) error {
	stream, err := u.reader.GetObject(id)
	if err != nil || stream.Key("Type").Name() != "ObjStm" || !stream.Key("Extends").IsNull() {
		return errDoubt
	}
	content, err := io.ReadAll(io.LimitReader(stream.Reader(), maxUnpacked+1))
	first := stream.Key("First").Int64()
	if err != nil || len(content) > maxUnpacked || first <= 0 || first > int64(len(content)) {
		return errDoubt
	}
	places := bytes.Fields(content[:first]) // a number and an offset for each object
	if int64(len(places)) != 2*stream.Key("N").Int64() {
		return errDoubt
	}
	for _, member := range members {
		if member.index < 0 || member.index >= len(places)/2 || string(places[2*member.index]) != strconv.Itoa(int(member.number)) {
			return errDoubt
		}
		offset, err := strconv.Atoi(string(places[2*member.index+1]))
		if err != nil || offset < 0 || offset > len(content)-int(first) {
			return errDoubt
		}
		s := scanner{data: content, pos: int(first) + offset}
		if _, err := s.value(); err != nil {
			return err
		}
	}
	return nil
}
