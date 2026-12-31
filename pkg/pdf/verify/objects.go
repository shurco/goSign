package verify

import (
	"regexp"
	"strconv"

	"github.com/digitorus/pdf"
)

var (
	streamStart = regexp.MustCompile(`^stream\r?\n`)
	streamEnd   = regexp.MustCompile(`^(?:\r\n|\n|\r)?endstream`) // where other programs look for it
)

// writtenObject is an object as it lies in the file.
type writtenObject struct {
	number  uint32
	entries map[string]node // of its dictionary
	content int             // where its stream begins, or 0
	end     int             // of the stream
}

// object reads an object and skips its stream.
func (r *revision) object() (writtenObject, error) {
	number, err := r.header()
	if err != nil {
		return writtenObject{}, err
	}
	value, err := r.value()
	if err != nil {
		return writtenObject{}, err
	}
	found := writtenObject{number: number, entries: value.entries}
	r.space()
	if _, err := r.match(streamStart); err == nil {
		length, ok := r.integer(value.entries["Length"])
		if !ok {
			// A number of its own, for a program that did not know the length when it began.
			found := reference.FindStringSubmatch(r.text(value.entries["Length"]))
			if found == nil {
				return writtenObject{}, errDoubt
			}
			number, _ := strconv.ParseUint(found[1], 10, 32) // value has checked it
			object, err := r.reader.GetObject(uint32(number))
			if err != nil || object.Kind() != pdf.Integer {
				return writtenObject{}, errDoubt
			}
			length = int(object.Int64())
		}
		if length < 0 || length > len(r.data)-r.pos {
			return writtenObject{}, errDoubt
		}
		found.content, found.end = r.pos, r.pos+length
		r.pos = found.end
		if _, err := r.match(streamEnd); err != nil {
			return writtenObject{}, err
		}
		_ = r.word("endobj") // Quartz of macOS forgets it. What comes next is checked in any case.
		return found, r.checkContent(found)
	}
	return found, r.word("endobj")
}

// isStream tells whether an object is a stream of this type.
func (r *revision) isStream(object writtenObject, kind string) bool {
	found, err := (&scanner{data: r.data, pos: object.entries["Type"].start}).name()
	return object.content > 0 && err == nil && found == kind
}

// startNear is where an object or a table begins if a table names this place. Some programs name the end
// of the line before.
func (r *revision) startNear(place int) int {
	const near = 64
	s := scanner{data: r.data[:min(place+near, len(r.data))], pos: place}
	s.space()
	return s.pos
}

// isIn tells whether the object is in its place among the objects of a stream.
func (o listedObject) isIn(members []packedObject) bool {
	return o.index >= 0 && o.index < len(members) && members[o.index].number == o.number
}

// packed reads the objects in an object stream like those outside of it.
func (r *revision) packed(stream writtenObject) ([]packedObject, error) {
	content, err := r.unpackStrictly(stream, objectStreamKeys)
	if err != nil {
		return nil, err
	}
	members, err := r.packedObjects(stream.entries, content)
	if err != nil || len(members) == 0 {
		return nil, err
	}
	s := scanner{data: content, pos: members[0].start, size: r.size}
	texts := map[uint32]string{}
	for _, member := range members {
		if s.space(); s.pos != member.start {
			return nil, errDoubt
		}
		value, err := s.value()
		if err != nil {
			return nil, err
		}
		// pdfTeX writes an object twice at times. Some programs take the first one, some go by the place.
		text := s.text(value)
		if first, twice := texts[member.number]; twice && first != text {
			return nil, errDoubt
		}
		texts[member.number] = text
	}
	if s.space(); s.pos != len(content) {
		return nil, errDoubt
	}
	r.references = append(r.references, s.references...)
	return members, nil
}
