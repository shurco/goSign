package verify

import (
	"bytes"
	"compress/zlib"
	"io"
	"slices"
	"strconv"
)

const (
	maxUnpacked = 32 << 20 // of one stream with objects or with a table
	maxColumns  = 1 << 16  // of a predictor
)

// text is a value as it is written.
func (s *scanner) text(n node) string { return string(s.data[n.start:n.end]) }

// integer reads a number that is written as digits and nothing else. All that a file of this size needs are short.
func (s *scanner) integer(n node) (int, bool) {
	text := s.text(n)
	if len(text) == 0 || len(text) > 9 || text[0] < '0' || text[0] > '9' {
		return 0, false
	}
	number, err := strconv.Atoi(text)
	return number, err == nil
}

// only is the value itself, or the only one in an array.
func only(n node) node {
	if len(n.items) == 1 {
		return n.items[0]
	}
	return n
}

// unpack reads a stream of the file that holds objects or a table. It knows the one way of packing that
// programs use for them, all others are an error. whole is false if the packed bytes are damaged: then
// content is what the library sees before it stops.
func (s *scanner) unpack(stream map[string]node, start int) (content []byte, whole bool, err error) {
	filter, packed := stream["Filter"]
	if !packed {
		length, ok := s.integer(stream["Length"])
		if !ok || length > len(s.data)-start {
			return nil, false, errDoubt
		}
		return s.data[start : start+length], true, nil
	}
	if s.text(only(filter)) != "/FlateDecode" {
		return nil, false, errDoubt
	}
	columns := 0
	if written, ok := stream["DecodeParms"]; ok && s.text(only(written)) != "null" {
		parameters := only(written).entries
		if columns, ok = s.integer(parameters["Columns"]); !ok || columns == 0 || columns > maxColumns || s.text(parameters["Predictor"]) != "12" {
			return nil, false, errDoubt
		}
	}

	reader, damage := zlib.NewReader(bytes.NewReader(s.data[start:]))
	if damage == nil {
		content, damage = io.ReadAll(io.LimitReader(reader, maxUnpacked+1))
	}
	if len(content) > maxUnpacked {
		return nil, false, ErrTooLarge
	}
	whole = damage == nil
	if columns > 0 {
		var allRows bool
		content, allRows = unpredict(content, columns)
		whole = whole && allRows
	}
	return content, whole, nil
}

// unpredict undoes the PNG filter Up: a row holds the differences to the row before.
func unpredict(rows []byte, columns int) (content []byte, whole bool) {
	last := make([]byte, columns)
	for row := range slices.Chunk(rows, 1+columns) {
		if len(row) < 1+columns || row[0] != 2 {
			return content, false
		}
		for i := range last {
			last[i] += row[1+i]
		}
		content = append(content, last...)
	}
	return content, true
}

// packedObject is one object inside of an object stream (ISO 32000-1, 7.5.7).
type packedObject struct {
	number uint32
	start  int
}

// packedObjects reads the list at the begin of an object stream. Every object lies behind the list.
func (s *scanner) packedObjects(stream map[string]node, content []byte) ([]packedObject, error) {
	count, ok := s.integer(stream["N"])
	first, valid := s.integer(stream["First"])
	if !ok || !valid || count > maxObjects || first == 0 || first > len(content) || first > 32*count+4096 {
		return nil, errDoubt
	}
	list := bytes.Fields(content[:first])
	if len(list) < 2*count {
		return nil, errDoubt
	}
	objects := make([]packedObject, count)
	for i := range objects {
		number, err := strconv.ParseUint(string(list[2*i]), 10, 32)
		offset, err2 := strconv.ParseUint(string(list[2*i+1]), 10, 32)
		if err != nil || err2 != nil || int(offset) > len(content)-first {
			return nil, errDoubt
		}
		objects[i] = packedObject{uint32(number), first + int(offset)}
	}
	return objects, nil
}
