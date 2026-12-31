package verify

import (
	"bytes"
	"strconv"
)

// What the library keeps of an object, in bytes: 128 for a value, and as much again for the room that a
// growing list has left. A new array or dictionary has eight places from the start, and a dictionary
// needs two words for each.
const (
	weightOfToken      = 256
	weightOfArray      = 1024
	weightOfDictionary = 1280
)

// maxContents is far more than an object has: one.
const maxContents = 64

// weigher finds the end of what the library reads from a place, and how much memory that takes. It has
// to see the same tokens as the library. Where the library gives up, it may go on, but never the other
// way round. It keeps nothing.
type weigher struct {
	data []byte
	pos  int
	left int // what may still be used
	most int // the highest number in a table
	gap  gap

	head     int   // the first dictionary, or -1
	contents []int // where streams can begin
}

// gap is the longest known run of spaces, without comments.
type gap struct{ start, end int }

// object weighs until a word that ends every object. It is false if there is not enough left.
//
// It does not look at the nesting. In an array the library reads on behind a stream, and behind the end
// of an object with a header of its own.
func (w *weigher) object() bool {
	w.space()
	if bytes.HasPrefix(w.data[w.pos:], []byte("xref")) && !w.table() {
		return false
	}
	w.head = -1
	ends := 1 // how many times endobj has to come
	if hasHeader(w.data, w.pos) {
		ends = 0
	}
	places := 0 // that the last array or dictionary has left
	for w.left >= 0 {
		w.space()
		start := w.pos
		word, ok := w.token()
		if !ok {
			return true
		}
		w.left -= w.pos - start
		if places--; places < 0 {
			w.left -= weightOfToken
		}
		switch word {
		case "[":
			w.left -= weightOfArray
			places = 8
		case "<<":
			w.left -= weightOfDictionary
			places = 2 * 8
			if w.head < 0 {
				w.head = start
			}
		case "]", ">>":
			places = 0
		case "obj":
			ends++
		case "endobj":
			if ends--; ends <= 0 {
				return w.left >= 0
			}
		case "stream":
			if len(w.contents) == maxContents {
				return false
			}
			w.pos = w.lineEnd()
			w.contents = append(w.contents, w.pos)
		}
	}
	return false
}

// hasHeader tells whether there is "12 0 obj": for the library, the object behind it belongs to the number.
func hasHeader(data []byte, start int) bool {
	w := weigher{data: data, pos: start}
	word := ""
	for range 3 {
		w.space()
		word, _ = w.token()
	}
	return word == "obj"
}

// table skips the entries of a cross-reference table: the library makes room for the highest number.
func (w *weigher) table() bool {
	w.pos += len("xref")
	for {
		w.space()
		start := w.pos
		if bytes.HasPrefix(w.data[w.pos:], []byte("trailer")) {
			w.pos += len("trailer")
			return true
		}
		if _, ok := w.token(); !ok || !isNumeric(w.data[start]) {
			return true // the library stops too
		}
		first, err := strconv.Atoi(string(w.data[start:w.pos]))
		w.space()
		start = w.pos
		if _, ok := w.token(); !ok {
			return true
		}
		count, err2 := strconv.Atoi(string(w.data[start:w.pos]))
		if err != nil || err2 != nil || first > maxReferences || count > maxReferences-max(first, 0) {
			return false
		}
		w.most = max(w.most, first+count)
		for range 3 * max(count, 0) {
			w.space()
			w.anyToken()
		}
	}
}

func (w *weigher) space() {
	for w.blanks(); w.pos < len(w.data) && w.data[w.pos] == '%'; w.blanks() {
		w.skipTo("\r\n")
	}
}

// blanks skips spaces, and the known gap in one step. The library looks for the end of the file backwards, 64 KB
// at a time: for each step this would go over all spaces at the end again, a minute for a file full of zeros.
func (w *weigher) blanks() {
	start := w.pos
	for w.pos < len(w.data) && isSpace(w.data[w.pos]) {
		if w.pos >= w.gap.start && w.pos < w.gap.end {
			w.pos = w.gap.end
			break
		}
		w.pos++
	}
	if w.pos-start > w.gap.end-w.gap.start {
		w.gap = gap{start, w.pos}
	}
}

// skipTo goes to the first of these characters, or to the end.
func (w *weigher) skipTo(characters string) {
	if length := bytes.IndexAny(w.data[w.pos:], characters); length >= 0 {
		w.pos += length
	} else {
		w.pos = len(w.data)
	}
}

// token skips one token. It returns the words that matter, and false where the library stops.
func (w *weigher) token() (word string, ok bool) {
	if w.pos == len(w.data) {
		return "", false
	}
	switch c := w.data[w.pos]; {
	case bytes.HasPrefix(w.data[w.pos:], []byte("<<")), bytes.HasPrefix(w.data[w.pos:], []byte(">>")):
		w.pos += 2
		return string([]byte{c, c}), true
	case c == '[' || c == ']' || c == '}':
		w.pos++
		return string(c), true
	case c == '(':
		w.literal()
		return "", true
	case c == '<':
		w.skipTo(">")
		w.pos = min(w.pos+1, len(w.data))
		return "", true
	case c == '/':
		w.pos++
		w.regular()
		return "", true
	case isDelimiter(c):
		return "", false
	}
	start := w.pos
	w.regular()
	if isNumeric(w.data[start]) {
		return "", true
	}
	switch text := string(w.data[start:min(w.pos, start+10)]); text {
	case "null", "true", "false", "R", "obj", "endobj", "stream":
		return text, true
	}
	return "", false
}

// anyToken is token for a place where the library takes every word.
func (w *weigher) anyToken() {
	start := w.pos
	if _, ok := w.token(); !ok && w.pos == start {
		w.pos = min(w.pos+1, len(w.data))
	}
}

func isNumeric(c byte) bool { return c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.' }

func (w *weigher) regular() {
	for w.pos < len(w.data) && !isSpace(w.data[w.pos]) && !isDelimiter(w.data[w.pos]) {
		w.pos++
	}
}

func (w *weigher) literal() {
	for open := 0; w.pos < len(w.data); w.pos++ {
		switch w.data[w.pos] {
		case '\\':
			w.pos++
		case '(':
			open++
		case ')':
			if open--; open == 0 {
				w.pos++
				return
			}
		}
	}
	w.pos = len(w.data)
}

// lineEnd is the place behind the end of this line, where the content of a stream begins.
func (w *weigher) lineEnd() int {
	rest := w.data[w.pos:]
	if bytes.HasPrefix(rest, []byte("\r\n")) {
		return w.pos + 2
	}
	return min(w.pos+1, len(w.data))
}
