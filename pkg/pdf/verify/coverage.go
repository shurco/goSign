package verify

import (
	"bytes"
	"encoding/hex"
	"regexp"
	"strconv"

	"github.com/digitorus/pdf"
)

// headerWindow is how far before its /Contents the object of a signature may begin.
const headerWindow = 1 << 20

var (
	byteRange      = regexp.MustCompile(`^\[[\x00\s]*0[\x00\s]+(\d+)[\x00\s]+(\d+)[\x00\s]+(\d+)[\x00\s]*\]$`)
	anyObjectStart = regexp.MustCompile(`\d+[\x00\s]+\d+[\x00\s]+obj\b`)
)

// covered returns the end of the bytes that a signature signs (ISO 32000-1, 12.8.1). They begin at the
// first byte of the file and have one gap, which is exactly the /Contents of this very signature. In
// any other gap somebody could hide something.
func covered(data []byte, signature pdf.Value) (int, error) {
	parts := signature.Key("ByteRange")
	if parts.Kind() != pdf.Array || parts.Len() != 4 {
		return 0, errDoubt
	}
	gap := parts.Index(1).Int64()
	if gap <= 0 || gap >= int64(len(data)) {
		return 0, errDoubt
	}
	dictionary, err := dictionaryAround(data, int(gap), signature.GetPtr().GetID())
	if err != nil {
		return 0, err
	}

	// The numbers come from the bytes again, not from the library: it cuts off what is over int64.
	written := dictionary.entries["ByteRange"]
	found := byteRange.FindSubmatch(data[written.start:written.end])
	if found == nil {
		return 0, errDoubt
	}
	var numbers [3]int64
	for i := range numbers {
		if numbers[i], err = strconv.ParseInt(string(found[i+1]), 10, 64); err != nil || numbers[i] != parts.Index(i+1).Int64() {
			return 0, errDoubt
		}
	}

	contents := dictionary.entries["Contents"]
	after, length := numbers[1], numbers[2]
	if data[contents.start] != '<' || int64(contents.end) != after || length <= 0 || length > int64(len(data))-after {
		return 0, errDoubt
	}
	signed := make([]byte, hex.DecodedLen(contents.end-contents.start-2))
	if _, err := hex.Decode(signed, data[contents.start+1:contents.end-1]); err != nil ||
		!bytes.Equal(signed, []byte(signature.Key("Contents").RawString())) {
		return 0, errDoubt
	}
	return int(after + length), nil
}

// dictionaryAround returns the dictionary of the object with this number that has its /Contents at gap.
func dictionaryAround(data []byte, gap int, number uint32) (node, error) {
	from := max(gap-headerWindow, 0)
	starts := anyObjectStart.FindAllIndex(data[from:gap], -1)
	if len(starts) == 0 {
		return node{}, errDoubt
	}
	s := scanner{data: data, pos: from + starts[len(starts)-1][0]}
	if found, err := s.header(); err != nil || found != number {
		return node{}, errDoubt
	}
	object, err := s.value()
	if err != nil {
		return node{}, err
	}
	return object.withContentsAt(gap)
}

// withContentsAt looks in a value and in everything inside it: a signature can lie in its field.
func (n node) withContentsAt(gap int) (node, error) {
	if contents, ok := n.entries["Contents"]; ok && contents.start == gap && contents.entries == nil {
		return n, nil
	}
	for _, entry := range n.entries {
		if entry.start < gap && gap < entry.end {
			return entry.withContentsAt(gap)
		}
	}
	for _, item := range n.items {
		if item.start < gap && gap < item.end {
			return item.withContentsAt(gap)
		}
	}
	return node{}, errDoubt
}
