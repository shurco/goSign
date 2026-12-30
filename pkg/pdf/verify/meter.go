package verify

import (
	"bytes"
	"slices"
	"strings"
)

// maxParsed is how much memory the objects of one revision may take in the library, as the weigher counts it.
// ponytail: an estimate for one reader, and up to three live at the same time. Only a process of its own
// with a memory limit would be a hard one.
const maxParsed = 256 << 20

// meter is the file up to the end of one revision, for one reader of the library.
//
// The library keeps every object that it reads, and an object takes up to 500 times its size in the
// file: two bytes are an empty array. Streams with objects are packed on top of that. So a small file
// could take all memory of the server. But the library reads every object from a place of its own, which
// is where it asks for bytes. There the meter weighs the object, before the library gets it.
type meter struct {
	*source
	end   int
	left  int           // of maxParsed
	next  int           // the end of the last read
	until int           // the end of the object that was read last
	heads map[int][]int // what can be the dictionary of a stream, by the place where its content begins
	paid  map[int]bool  // the same dictionaries
}

// maxHeads is far more than a file needs: only its last bytes are read twice.
const maxHeads = 8

func (s *source) meter(end int) *meter {
	return &meter{source: s, end: end, left: maxParsed, heads: map[int][]int{}, paid: map[int]bool{}}
}

func (m *meter) ReadAt(p []byte, offset int64) (int, error) {
	if m.ctx.Err() == nil && !m.refused && offset >= 0 && offset < int64(m.end) {
		start := int(offset)
		if heads, isStream := m.heads[start]; isStream {
			m.until = start
			m.refused = !m.payPacked(heads, start)
		} else if start != m.next || start >= m.until {
			m.refused = !m.pay(start)
		}
	}
	if err := m.ctx.Err(); err != nil {
		return 0, err
	}
	if m.refused {
		return 0, ErrTooLarge
	}
	n, err := bytes.NewReader(m.data[:m.end]).ReadAt(p, offset)
	m.next = int(offset) + n
	return n, err
}

// pay takes what the library is going to read from the place out of the budget.
func (m *meter) pay(start int) bool {
	w := weigher{data: m.data[:m.end], pos: start, left: m.left}
	if !w.object() {
		return false
	}
	m.left, m.until = w.left, w.pos
	for _, content := range w.contents {
		heads := m.heads[content]
		if w.head < 0 || slices.Contains(heads, w.head) {
			continue
		}
		if len(heads) == maxHeads {
			return false
		}
		m.heads[content] = append(heads, w.head)
	}
	return true
}

// payPacked pays for all objects in a stream, when the library begins to unpack it. The library does
// that again for each of them, but keeps each only once.
func (m *meter) payPacked(heads []int, start int) bool {
	head, stream := -1, map[string]node{}
	syntax := scanner{data: m.data}
	for _, candidate := range heads {
		syntax.pos = candidate
		dictionary, err := syntax.value()
		if err != nil {
			return false
		}
		if syntax.word("stream") != nil {
			continue // a dictionary inside of another one
		}
		if head >= 0 {
			return false // the bytes mean two different streams
		}
		head, stream = candidate, dictionary.entries
	}
	if head < 0 || m.paid[head] {
		return true
	}
	weight, known := m.packed[head]
	if !known {
		var ok bool
		if weight, ok = m.weighPacked(syntax, stream, start); !ok {
			return false
		}
		m.packed[head] = weight
	}
	m.paid[head] = true
	m.left -= weight
	return m.left >= 0
}

// weighPacked is false for a stream with objects that nobody should unpack. It reads the whole file, so
// that the weight is good for every revision.
func (s *source) weighPacked(syntax scanner, stream map[string]node, start int) (int, bool) {
	kind := syntax.text(stream["Type"])
	if kind != "/XRef" && kind != "/ObjStm" {
		// The library unpacks only these two. In another way of writing it could still be one.
		return 0, !strings.Contains(kind, "#") && (kind == "" || kind[0] == '/')
	}
	content, _, err := syntax.unpack(stream, start)
	s.unpacked += len(content)
	if err != nil || s.unpacked > maxParsed {
		return 0, false
	}
	if kind == "/XRef" {
		return 0, syntax.hasSmallTable(stream)
	}
	objects, err := syntax.packedObjects(stream, content)
	if err != nil {
		return 0, false
	}
	left := maxParsed
	members := scanner{data: content}
	for _, object := range objects {
		// No word ends an object here. A correct one ends for the library where it ends for the scanner,
		// any other can go on to the end of the stream.
		end := len(content)
		members.pos = object.start
		if _, err := members.value(); err == nil && !hasHeader(content, object.start) {
			end = members.pos
		}
		w := weigher{data: content[:end], pos: object.start, left: left}
		if !w.object() {
			return 0, false
		}
		left = w.left
	}
	return maxParsed - left, true
}

// hasSmallTable looks at the numbers of the objects: the library makes room for all up to the highest.
func (s *scanner) hasSmallTable(stream map[string]node) bool {
	index := stream["Index"].items
	if _, ok := stream["Index"]; !ok {
		size, ok := s.integer(stream["Size"])
		return ok && size <= maxReferences
	}
	for i := 0; i+1 < len(index); i += 2 {
		first, ok := s.integer(index[i])
		count, valid := s.integer(index[i+1])
		if !ok || !valid || first+count > maxReferences {
			return false
		}
	}
	return true
}
