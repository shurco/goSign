package verify

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// listedObject is an entry of a cross-reference table.
type listedObject struct {
	number uint32
	offset int    // from the begin of the file
	stream uint32 // the object stream that holds it, or 0
	index  int    // inside the stream
}

// table is what an update says about its objects.
type table struct {
	listed []listedObject
	id     uint32 // the number of a table that is a stream: it may list itself
}

var (
	tableStart   = regexp.MustCompile(`^xref[\x00\s]+`)
	tableSection = regexp.MustCompile(`^(\d{1,10}) (\d{1,7}) ?(?:\r\n|\n|\r)`)
	tableEntry   = regexp.MustCompile(`^(\d{10}) (\d{5}) ([nf])(?: \r| \n|\r\n)`) // PDFium counts on 20 bytes
)

// readTable reads the entries as they are written: the library leaves out those of freed objects, and
// then shows the old object, which other programs do not.
func (u *update) readTable() error {
	if _, err := u.match(tableStart); err != nil {
		return err
	}
	for {
		section, err := u.match(tableSection)
		if err != nil {
			break
		}
		first, _ := strconv.Atoi(string(section[0])) // the patterns allow only small numbers
		count, _ := strconv.Atoi(string(section[1]))
		for i := range count {
			entry, err := u.match(tableEntry)
			if err != nil {
				return err
			}
			kind := 1
			if entry[2][0] == 'f' {
				kind = 0
			}
			offset, _ := strconv.Atoi(string(entry[0]))
			generation, _ := strconv.Atoi(string(entry[1]))
			if err := u.list(kind, first+i, offset, generation); err != nil {
				return err
			}
		}
	}
	if err := u.word("trailer"); err != nil {
		return err
	}
	trailer, err := u.value()
	if err != nil {
		return err
	}
	return u.checkTrailer(trailer.entries)
}

// checkTrailer compares the entries that lead to everything else with what the library made of them.
func (u *update) checkTrailer(trailer map[string]node) error {
	_, hybrid := trailer["XRefStm"]
	_, encrypted := trailer["Encrypt"]
	size, ok := u.integer(trailer["Size"])
	previous, valid := u.integer(trailer["Prev"])
	root := fmt.Sprintf("%d 0 R", u.reader.Trailer().Key("Root").GetPtr().GetID())
	if hybrid || encrypted || !ok || !valid || size != u.size || int64(previous) != u.before.XrefInformation.StartPos ||
		string(bytes.Join(bytes.Fields([]byte(u.text(trailer["Root"]))), []byte(" "))) != root {
		return errDoubt
	}
	return nil
}

// The entries that streams with objects and with tables may have in an update. Others can change how a
// program unpacks them, for example those that point at another file.
var (
	objectStreamKeys = []string{"Type", "N", "First", "Length", "Filter", "DecodeParms"}
	tableStreamKeys  = []string{"Type", "Size", "W", "Index", "Prev", "Root", "Info", "ID", "Length", "Filter", "DecodeParms"}
)

// unpackStrictly is unpack for an update: with a single way to write and to read the stream.
func (u *update) unpackStrictly(stream map[string]node, start int, keys []string) ([]byte, error) {
	for key := range stream {
		if !slices.Contains(keys, key) {
			return nil, errDoubt
		}
	}
	filter, packed := stream["Filter"]
	parameters, predicted := stream["DecodeParms"]
	if packed && u.text(filter) != "/FlateDecode" || predicted && (!packed || len(parameters.entries) != 2) {
		return nil, errDoubt
	}
	length, ok := u.integer(stream["Length"])
	if !ok || length > len(u.data)-start {
		return nil, errDoubt
	}
	bounded := scanner{data: u.data[:start+length]}
	content, whole, err := bounded.unpack(stream, start)
	if err != nil || !whole {
		return nil, errDoubt
	}
	return content, nil
}

func (u *update) readStream() error {
	u.size++ // pdfsign gives its table the first number that is too high, which harms nobody
	written, err := u.object()
	u.size--
	if err != nil {
		return err
	}
	if err := u.checkTrailer(written.entries); err != nil {
		return err
	}
	// A number of its own, so that no older reference leads to it.
	if u.table.id = written.number; !u.isNew(written.number) {
		return errDoubt
	}
	content, err := u.unpackStrictly(written.entries, written.content, tableStreamKeys)
	if err != nil {
		return err
	}
	widths, index := written.entries["W"].items, written.entries["Index"].items
	if len(widths) != 3 || len(index) == 0 || len(index)%2 != 0 {
		return errDoubt // without Index it lists every object, which is not an update
	}
	var ends [3]int // of the parts of one entry
	total := 0
	for i := range widths {
		width, ok := u.integer(widths[i])
		if !ok || width > 8 {
			return errDoubt
		}
		total += width
		ends[i] = total
	}
	for i := 0; i < len(index); i += 2 {
		first, ok := u.integer(index[i])
		count, valid := u.integer(index[i+1])
		if !ok || !valid || total == 0 || count > len(content)/total {
			return errDoubt
		}
		for n := range count {
			entry := content[n*total : (n+1)*total]
			kind := 1
			if ends[0] > 0 {
				kind = number(entry[:ends[0]])
			}
			if err := u.list(kind, first+n, number(entry[ends[0]:ends[1]]), number(entry[ends[1]:])); err != nil {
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
func (u *update) list(kind, id, second, third int) error {
	if kind == 0 && id == 0 {
		return nil // the head of the list of free objects
	}
	if id <= 0 || id >= u.size || len(u.table.listed) >= maxObjects {
		return errDoubt
	}
	switch kind {
	case 1:
		if third != 0 {
			return errDoubt // a reference with another generation leads somewhere in one program only
		}
		u.table.listed = append(u.table.listed, listedObject{number: uint32(id), offset: second})
	case 2:
		if second <= 0 || second > maxReferences {
			return errDoubt
		}
		u.table.listed = append(u.table.listed, listedObject{number: uint32(id), stream: uint32(second), index: third})
	default:
		return errDoubt
	}
	return nil
}
