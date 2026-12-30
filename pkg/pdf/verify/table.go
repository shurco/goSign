package verify

import (
	"io"
	"regexp"
	"strconv"
)

// listedObject is an entry of a cross-reference table.
type listedObject struct {
	number uint32
	offset int    // from the begin of the file
	stream uint32 // the object stream that holds it, or 0
	index  int    // inside the stream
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
			kind, offset := 1, 0
			if entry[2][0] == 'f' {
				kind = 0
			} else {
				offset, _ = strconv.Atoi(string(entry[0]))
			}
			if err := u.list(kind, first+i, offset, 0); err != nil {
				return err
			}
		}
	}
	if err := u.word("trailer"); err != nil {
		return err
	}
	trailer, err := u.value()
	if err != nil || trailer.entries == nil {
		return errDoubt
	}
	return nil
}

func (u *update) readStream() error {
	var err error
	if u.tableID, err = u.object(); err != nil {
		return err
	}
	stream := u.reader.Trailer()
	var widths [3]int
	total := 0
	for i := range widths {
		widths[i] = int(stream.Key("W").Index(i).Int64())
		if widths[i] < 0 || widths[i] > 8 {
			return errDoubt
		}
		total += widths[i]
	}
	index := stream.Key("Index")
	if stream.Key("W").Len() != 3 || total == 0 || index.Len() == 0 || index.Len()%2 != 0 {
		return errDoubt // without Index it lists every object, which is not an update
	}
	content := stream.Reader()
	entry := make([]byte, total)
	for i := 0; i < index.Len(); i += 2 {
		first, count := index.Index(i).Int64(), index.Index(i+1).Int64()
		if first < 0 || first > maxReferences || count < 0 || count > maxObjects {
			return errDoubt
		}
		for n := range int(count) {
			if _, err := io.ReadFull(content, entry); err != nil {
				return errDoubt
			}
			kind := 1
			if widths[0] > 0 {
				kind = number(entry[:widths[0]])
			}
			second := number(entry[widths[0] : widths[0]+widths[1]])
			if err := u.list(kind, int(first)+n, second, number(entry[widths[0]+widths[1]:])); err != nil {
				return err
			}
		}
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

// list adds an entry. Kind 0 is a free object, 1 an object at an offset, 2 one in an object stream.
func (u *update) list(kind, id, second, third int) error {
	if kind == 0 && id == 0 {
		return nil // the head of the list of free objects
	}
	if id <= 0 || id >= int(u.reader.Trailer().Key("Size").Int64()) || len(u.listed) >= maxObjects {
		return errDoubt
	}
	switch kind {
	case 1:
		u.listed = append(u.listed, listedObject{number: uint32(id), offset: second})
	case 2:
		if second <= 0 || second > maxReferences {
			return errDoubt
		}
		u.listed = append(u.listed, listedObject{number: uint32(id), stream: uint32(second), index: third})
	default:
		return errDoubt
	}
	return nil
}
