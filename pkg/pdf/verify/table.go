package verify

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/digitorus/pdf"
)

// listedObject is an entry of a cross-reference table.
type listedObject struct {
	number     uint32
	free       bool
	generation int
	offset     int    // from the begin of the file
	stream     uint32 // the object stream that holds it, or 0
	index      int    // inside the stream
}

// table is a cross-reference table with its trailer.
type table struct {
	start, end int
	listed     []listedObject
	id         uint32 // the number of a table that is a stream: it may list itself
	trailer    map[string]node
	previous   int // the place of the table before it, or -1
	second     int // the place of the one in /XRefStm, or 0
}

// revision reads tables and objects as they lie in the first bytes of a file.
type revision struct {
	scanner
	source  *source
	reader  *pdf.Reader // of the same bytes
	table   table       // that was read last
	entries int         // of all tables
}

func (s *source) revision(end int) (revision, error) {
	reader, err := s.open(end)
	if err != nil {
		return revision{}, errDoubt
	}
	size := reader.Trailer().Key("Size").Int64()
	if size <= 0 || size > maxReferences {
		return revision{}, errDoubt
	}
	return revision{source: s, scanner: scanner{data: s.data[:end], size: int(size)}, reader: reader}, nil
}

// readTable reads the table at a place.
func (r *revision) readTable(place int) error {
	r.pos = r.startNear(place)
	r.table = table{start: r.pos}
	var err error
	if bytes.HasPrefix(r.rest(), []byte("xref")) {
		err = r.readEntries()
	} else {
		err = r.readStream()
	}
	r.table.end = r.pos
	return err
}

var (
	tableStart   = regexp.MustCompile(`^xref[\x00\s]+`)
	tableSection = regexp.MustCompile(`^(\d{1,10}) (\d{1,7}) ?(?:\r\n|\n|\r)`)
	tableEntry   = regexp.MustCompile(`^(\d{10}) (\d{5}) ([nf])(?: \r| \n|\r\n)`) // PDFium counts on 20 bytes
)

// readEntries reads the entries as they are written: the library leaves out those of freed objects, and
// then shows the old object, which other programs do not.
func (r *revision) readEntries() error {
	if _, err := r.match(tableStart); err != nil {
		return err
	}
	for {
		section, err := r.match(tableSection)
		if err != nil {
			break
		}
		first, _ := strconv.Atoi(string(section[0])) // the patterns allow only small numbers
		count, _ := strconv.Atoi(string(section[1]))
		for i := range count {
			entry, err := r.match(tableEntry)
			if err != nil {
				return err
			}
			kind := 1
			if entry[2][0] == 'f' {
				kind = 0
			}
			if kind == 0 && first == 1 && i == 0 {
				return errDoubt // some programs then count from 0, and all numbers in the section are other ones
			}
			offset, _ := strconv.Atoi(string(entry[0]))
			generation, _ := strconv.Atoi(string(entry[1]))
			if err := r.list(kind, first+i, offset, generation); err != nil {
				return err
			}
		}
	}
	if err := r.word("trailer"); err != nil {
		return err
	}
	trailer, err := r.value()
	if err != nil {
		return err
	}
	return r.checkTrailer(trailer.entries)
}

// checkTrailer reads the entries that lead to everything else.
func (r *revision) checkTrailer(trailer map[string]node) error {
	_, encrypted := trailer["Encrypt"]
	_, ok := r.integer(trailer["Size"])
	if encrypted || !ok {
		return errDoubt
	}
	r.table.trailer, r.table.previous = trailer, -1
	for key, place := range map[string]*int{"Prev": &r.table.previous, "XRefStm": &r.table.second} {
		if written, ok := trailer[key]; ok {
			if *place, ok = r.integer(written); !ok {
				return errDoubt
			}
		}
	}
	return nil
}

// isNewest compares the trailer with what the library made of the last one in the file.
func (r *revision) isNewest() bool {
	size, _ := r.integer(r.table.trailer["Size"])
	root := fmt.Sprintf("%d 0 R", r.reader.Trailer().Key("Root").GetPtr().GetID())
	return size == r.size && string(bytes.Join(bytes.Fields([]byte(r.text(r.table.trailer["Root"]))), []byte(" "))) == root
}

// The entries that streams with objects and with tables may have in an update. Others can change how a
// program unpacks them, for example those that point at another file.
var (
	objectStreamKeys = []string{"Type", "N", "First", "Extends", "Length", "Filter", "DecodeParms"}
	tableStreamKeys  = []string{"Type", "Size", "W", "Index", "Prev", "Root", "Info", "ID", "Length", "Filter", "DecodeParms"}
)

// unpackStrictly is unpack with a single way to write the stream. checkContent has seen that nothing is damaged.
func (r *revision) unpackStrictly(object writtenObject, keys []string) ([]byte, error) {
	stream := object.entries
	for key := range stream {
		if !slices.Contains(keys, key) {
			return nil, errDoubt
		}
	}
	filter, packed := stream["Filter"]
	parameters, predicted := stream["DecodeParms"]
	if packed && r.text(only(filter)) != "/FlateDecode" || predicted && (!packed || len(parameters.entries) != 2) {
		return nil, errDoubt
	}
	if !packed {
		return r.data[object.content:object.end], nil
	}
	bounded := scanner{data: r.data[:object.end]}
	content, whole, err := bounded.unpack(stream, object.content)
	if r.source.unpacked += len(content); r.source.unpacked > maxParsed {
		return nil, ErrTooLarge
	}
	if err != nil || !whole {
		return nil, errDoubt
	}
	return content, nil
}

func (r *revision) readStream() error {
	r.size++ // pdfsign gives its table the first number that is too high, which harms nobody
	written, err := r.object()
	r.size--
	if err != nil {
		return err
	}
	if err := r.checkTrailer(written.entries); err != nil {
		return err
	}
	r.table.id = written.number
	content, err := r.unpackStrictly(written, tableStreamKeys)
	if err != nil {
		return err
	}
	widths, index := written.entries["W"].items, written.entries["Index"].items
	if _, ok := written.entries["Index"]; !ok {
		index = []node{{}, written.entries["Size"]} // from 0 on
	}
	if len(widths) != 3 || len(index)%2 != 0 {
		return errDoubt
	}
	var ends [3]int // of the parts of one entry
	total := 0
	for i := range widths {
		width, ok := r.integer(widths[i])
		if !ok || width > 8 {
			return errDoubt
		}
		total += width
		ends[i] = total
	}
	for i := 0; i < len(index); i += 2 {
		first, ok := r.integer(index[i])
		ok = ok || index[i].end == 0
		count, valid := r.integer(index[i+1])
		if !ok || !valid || total == 0 || count > len(content)/total {
			return errDoubt
		}
		for n := range count {
			entry := content[n*total : (n+1)*total]
			kind := 1
			if ends[0] > 0 {
				kind = number(entry[:ends[0]])
			}
			if err := r.list(kind, first+n, number(entry[ends[0]:ends[1]]), number(entry[ends[1]:])); err != nil {
				return err
			}
		}
		content = content[count*total:]
	}
	if len(content) > 0 {
		return errDoubt
	}
	return nil
}

func number(bytes []byte) int {
	n := 0
	for _, b := range bytes {
		n = n<<8 | int(b)
	}
	return n
}

// list adds an entry. Kind 0 is a free object, 1 an object at an offset with a generation, 2 one in an
// object stream with its place there.
func (r *revision) list(kind, id, second, third int) error {
	if r.entries++; r.entries > maxEntries {
		return ErrTooLarge
	}
	object := listedObject{number: uint32(id)}
	switch kind {
	case 0:
		object.free = true
	case 1:
		object.offset, object.generation = second, third
		object.free = second == 0 // Quartz of macOS does not mark them
	case 2:
		if second <= 0 || second > maxReferences {
			return errDoubt
		}
		object.stream, object.index = uint32(second), third
	default:
		return errDoubt
	}
	if id == 0 && object.free {
		return nil // the head of the list of free objects
	}
	if id <= 0 || id >= r.size {
		return errDoubt
	}
	r.table.listed = append(r.table.listed, object)
	return nil
}
