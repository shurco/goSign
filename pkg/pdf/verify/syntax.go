package verify

import (
	"bytes"
	"errors"
	"math"
	"regexp"
	"strconv"
)

const (
	maxDepth = 63        // of arrays and dictionaries in each other: PDFium gives up behind it and goes on in the middle
	maxWord  = 255       // of a name or a number: PDFium forgets the rest
	maxNodes = 1_000_000 // of one value
)

// errDoubt is every reason not to trust a change of a file: a difference, and also what this package
// does not understand. It never leaves the package, the report says only that a check failed.
var errDoubt = errors.New("verify: the bytes cannot be trusted")

// node is a value in the bytes of a file.
type node struct {
	start, end int
	entries    map[string]node // of a dictionary
	items      []node          // of an array
}

// scanner reads PDF syntax from bytes. The parser of the library reads the values, this one is for
// what the library does not tell: where a value is, and whether other programs could read it in
// another way. It is stricter than the standard.
type scanner struct {
	data []byte
	pos  int

	// size is one more than the highest number of an object. With it, as in the updates of a file,
	// references have to stay below it and have no generation: programs disagree about both.
	size       int
	references []uint32 // the numbers of the objects that the values refer to, collected with size
	nodes      int      // of the value that is read now
}

func isSpace(c byte) bool { return bytes.IndexByte([]byte("\x00\t\n\f\r "), c) >= 0 }

func isDelimiter(c byte) bool { return bytes.IndexByte([]byte("()<>[]{}/%"), c) >= 0 }

func (s *scanner) rest() []byte { return s.data[s.pos:] }

// space skips spaces and comments. It stops at the end of a revision, which is not a comment.
func (s *scanner) space() {
	for ; s.pos < len(s.data); s.pos++ {
		if isSpace(s.data[s.pos]) {
			continue
		}
		if s.data[s.pos] != '%' {
			return
		}
		line := s.rest()
		if end := bytes.IndexAny(line, "\r\n"); end >= 0 {
			line = line[:end]
		}
		if bytes.Contains(line, endOfFile) {
			return
		}
		s.pos += len(line) - 1
	}
}

// word skips spaces and then exactly this text.
func (s *scanner) word(text string) error {
	s.space()
	if !bytes.HasPrefix(s.rest(), []byte(text)) {
		return errDoubt
	}
	s.pos += len(text)
	return nil
}

// match skips what the pattern finds at this place and returns its groups. The pattern begins with ^.
func (s *scanner) match(pattern *regexp.Regexp) ([][]byte, error) {
	found := pattern.FindSubmatch(s.rest())
	if found == nil {
		return nil, errDoubt
	}
	s.pos += len(found[0])
	return found[1:], nil
}

var objectHeader = regexp.MustCompile(`^(\d{1,10})[\x00\s]+(\d{1,5})[\x00\s]+obj`)

// header reads "12 0 obj" and returns the number.
func (s *scanner) header() (uint32, error) {
	s.space()
	found, err := s.match(objectHeader)
	if err != nil {
		return 0, err
	}
	return s.objectNumber(found)
}

// objectNumber takes the two numbers before obj and R.
func (s *scanner) objectNumber(found [][]byte) (uint32, error) {
	number, err := strconv.ParseUint(string(found[0]), 10, 32) // what is over 32 bits wraps in the library
	if err != nil || len(found[0]) > maxWord || s.size > 0 && (number == 0 || number >= uint64(s.size) || string(found[1]) != "0") {
		return 0, errDoubt
	}
	return uint32(number), nil
}

var (
	reference = regexp.MustCompile(`^(\d+)[\x00\s]+(\d+)[\x00\s]+R`)
	simple    = regexp.MustCompile(`^(?:([+-]?(?:\d+\.?\d*|\.\d+))|true|false|null)`)
)

// value reads one value, which can be a dictionary but not a stream.
func (s *scanner) value() (node, error) {
	s.nodes = 0
	return s.nested(0)
}

func (s *scanner) nested(depth int) (node, error) {
	s.space()
	s.nodes++
	if s.nodes > maxNodes {
		return node{}, ErrTooLarge
	}
	if depth > maxDepth || s.pos == len(s.data) {
		return node{}, errDoubt
	}
	found := node{start: s.pos}
	var err error
	switch c := s.data[s.pos]; {
	case bytes.HasPrefix(s.rest(), []byte("<<")):
		found.entries, err = s.dictionary(depth)
	case c == '[':
		found.items, err = s.array(depth)
	case c == '<':
		err = s.hexString()
	case c == '(':
		err = s.literal()
	case c == '/':
		_, err = s.name()
	default:
		err = s.plain()
		if s.pos < len(s.data) && !isSpace(s.data[s.pos]) && !isDelimiter(s.data[s.pos]) {
			err = errDoubt // a longer word
		}
	}
	found.end = s.pos
	return found, err
}

// plain reads a reference, a number or a word.
func (s *scanner) plain() error {
	if found, err := s.match(reference); err == nil {
		number, err := s.objectNumber(found)
		if s.size > 0 {
			s.references = append(s.references, number)
		}
		return err
	}
	found, err := s.match(simple)
	if err != nil {
		return err
	}
	// Programs keep a number in 32 bits, and each has its own way with what does not fit.
	if number, _ := strconv.ParseFloat(string(found[0]), 64); number < math.MinInt32 || number > math.MaxInt32 || len(found[0]) > maxWord {
		return errDoubt
	}
	return nil
}

// dictionary refuses a key with two different values: one program takes the first, another the last. Only
// the version of PDF may differ, which changes nothing on a page: pdfsign writes its own next to an old one.
func (s *scanner) dictionary(depth int) (map[string]node, error) {
	s.pos += len("<<")
	entries := map[string]node{}
	for {
		s.space()
		if bytes.HasPrefix(s.rest(), []byte(">>")) {
			s.pos += len(">>")
			return entries, nil
		}
		key, err := s.name()
		if err != nil {
			return nil, err
		}
		value, err := s.nested(depth + 1)
		if err != nil {
			return nil, err
		}
		if old, ok := entries[key]; ok && key != "Version" && !bytes.Equal(s.data[old.start:old.end], s.data[value.start:value.end]) {
			return nil, errDoubt
		}
		entries[key] = value
	}
}

func (s *scanner) array(depth int) ([]node, error) {
	s.pos++
	var items []node
	for {
		s.space()
		if s.pos < len(s.data) && s.data[s.pos] == ']' {
			s.pos++
			return items, nil
		}
		item, err := s.nested(depth + 1)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
}

// name returns the name without its slash and with #20 as the character. PDFium takes the bytes 80 and FF
// for spaces, and for others a name ends at the character 0.
func (s *scanner) name() (string, error) {
	if s.pos == len(s.data) || s.data[s.pos] != '/' {
		return "", errDoubt
	}
	s.pos++
	start := s.pos
	var name []byte
	for ; s.pos < len(s.data) && !isSpace(s.data[s.pos]) && !isDelimiter(s.data[s.pos]); s.pos++ {
		c := s.data[s.pos]
		if c == 0x80 || c == 0xFF {
			return "", errDoubt
		}
		if c == '#' {
			if s.pos+2 >= len(s.data) {
				return "", errDoubt
			}
			code, err := strconv.ParseUint(string(s.data[s.pos+1:s.pos+3]), 16, 8)
			if err != nil || code == 0 {
				return "", errDoubt
			}
			c = byte(code)
			s.pos += 2
		}
		name = append(name, c)
	}
	if s.pos-start > maxWord {
		return "", errDoubt
	}
	return string(name), nil
}

var hexDigits = regexp.MustCompile(`^<[0-9A-Fa-f\x00\s]*>`)

func (s *scanner) hexString() error {
	_, err := s.match(hexDigits)
	return err
}

func (s *scanner) literal() error {
	for open := 0; s.pos < len(s.data); s.pos++ {
		switch s.data[s.pos] {
		case '\\':
			s.pos++
		case '(':
			open++
		case ')':
			if open--; open == 0 {
				s.pos++
				return nil
			}
		}
	}
	return errDoubt
}
