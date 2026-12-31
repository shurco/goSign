package verify

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/ascii85"
	"encoding/hex"
	"io"
	"slices"
)

// maxInflated is for the bytes of all streams of a file. Nothing keeps them, so it only limits the time.
const maxInflated = 4 << 30

// checkContent wants every program to unpack a stream to the same bytes. Behind a mistake in packed data
// one shows what came before it, another one also what comes after. So there may be none.
func (r *revision) checkContent(object writtenObject) error {
	filters, err := r.filters(object.entries)
	if err != nil {
		return err
	}
	kind, _, err := r.values(object.entries, "Subtype")
	if err != nil {
		return err
	}
	// A picture has formats of its own. In what draws a page some programs also unpack a photo, or samples of
	// another size than a byte, and others do not.
	_, draws := object.entries["BBox"]
	isPicture := slices.Equal(kind, []string{"/Image"}) && !draws
	if !isPicture && slices.ContainsFunc(filters, func(f filter) bool { return f.name == "picture" || f.predictor > 1 && f.bits != 8 }) {
		return errDoubt
	}
	data := r.data[object.content:object.end]
	if len(filters) > 0 && filters[len(filters)-1].name == "picture" {
		filters = filters[:len(filters)-1]
	}
	if len(filters) > 0 && filters[0].name == "ASCIIHex" {
		data, err = unHex(data)
		filters = filters[1:]
	} else if len(filters) > 0 && filters[0].name == "ASCII85" {
		data, err = un85(data)
		filters = filters[1:]
	}
	if err != nil || len(filters) > 1 {
		return errDoubt
	}
	if len(filters) == 0 || len(data) == 0 {
		return nil
	}
	return r.source.checkPacked(filters[0], data)
}

// characters are those before the end mark, without spaces. Programs disagree about other spaces than these.
func characters(data []byte, end string) (found []byte, ended bool) {
	found, _, ended = bytes.Cut(data, []byte(end))
	return slices.DeleteFunc(bytes.Clone(found), func(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }), ended
}

func un85(data []byte) ([]byte, error) {
	found, ended := characters(data, "~")
	if !ended || slices.ContainsFunc(found, func(c byte) bool { return c < '!' }) { // the decoder skips these
		return nil, errDoubt
	}
	return io.ReadAll(ascii85.NewDecoder(bytes.NewReader(found)))
}

func unHex(data []byte) ([]byte, error) {
	digits, _ := characters(data, ">")
	if len(digits)%2 == 1 {
		digits = append(digits, '0')
	}
	return hex.AppendDecode(nil, digits)
}

// checkPacked unpacks the data and looks at the rows for a predictor.
func (s *source) checkPacked(f filter, data []byte) error {
	rows := &rowReader{source: s}
	if f.predictor >= 10 {
		rows.length = 1 + f.row
	}
	out := bufio.NewWriter(rows)
	var err error
	switch f.name {
	case "Flate":
		err = inflate(out, data)
	case "LZW":
		err = unLZW(out, data, f.early)
	case "RunLength":
		err = unRunLength(out, data)
	default:
		return errDoubt
	}
	if rows.err != nil {
		return rows.err // of the time or of the limit
	}
	if err != nil {
		return errDoubt
	}
	if err := out.Flush(); err != nil {
		return err
	}
	if rows.place != 0 {
		return errDoubt // a part of a row
	}
	return nil
}

// rowReader reads unpacked bytes, and of each row only the number of its predictor.
type rowReader struct {
	source *source
	length int // of a row, or 0 if there are none
	place  int // in the row
	err    error
}

func (r *rowReader) Write(p []byte) (int, error) {
	r.err = r.source.ctx.Err()
	if r.source.inflated += int64(len(p)); r.source.inflated > maxInflated {
		r.err = ErrTooLarge
	}
	if r.length > 0 && r.err == nil {
		for i := (r.length - r.place) % r.length; i < len(p); i += r.length {
			if p[i] > 4 {
				r.err = errDoubt
			}
		}
		r.place = (r.place + len(p)) % r.length
	}
	return len(p), r.err
}

// inflate wants the header that all programs accept. The checksum behind the data can be wrong or missing.
// Acrobat leaves out the last block at times and ends with an empty one, so that more could follow.
func inflate(out *bufio.Writer, data []byte) error {
	const deflate, largestWindow, dictionary = 8, 7, 1 << 5
	if len(data) < 2 || data[0]&15 != deflate || data[0]>>4 > largestWindow || data[1]&dictionary != 0 || (int(data[0])<<8|int(data[1]))%31 != 0 {
		return errDoubt
	}
	packed := io.Reader(bytes.NewReader(data[2:]))
	if emptyBlock := []byte{0, 0, 0xFF, 0xFF}; bytes.HasSuffix(data, emptyBlock) {
		packed = io.MultiReader(packed, bytes.NewReader(append([]byte{1}, emptyBlock...)))
	}
	_, err := io.Copy(out, flate.NewReader(packed))
	return err
}

// unLZW unpacks what ISO 32000-1, 7.4.4 describes.
func unLZW(out *bufio.Writer, data []byte, early int) error {
	const clearTable, end, size = 256, 257, 4096
	var (
		before [size]int // the code of the text without its last byte
		last   [size]byte
		text   [size]byte // filled from its end
		first  byte       // of the text before
		bits   int
	)
	next, width, held, previous := end+1, 9, 0, -1
	for _, b := range data {
		bits = (bits<<8 | int(b)) & 0xFFFFFF
		if held += 8; held < width {
			continue
		}
		held -= width
		code := bits >> held & (1<<width - 1)
		switch {
		case code == end:
			return nil
		case code == clearTable:
			next, width, previous = end+1, 9, -1
			continue
		case code > next, code >= clearTable && previous < 0:
			return errDoubt
		}
		start, rest := size, code
		if code == next { // the text before and its first byte again
			start--
			text[start], rest = first, previous
		}
		for ; rest > end; rest = before[rest] {
			start--
			text[start] = last[rest]
		}
		start--
		text[start] = byte(rest)
		first = text[start]
		if _, err := out.Write(text[start:]); err != nil {
			return err
		}
		if previous >= 0 && next < size {
			before[next], last[next] = previous, first
			next++
		}
		if previous = code; next+early >= 1<<width && width < 12 {
			width++
		}
	}
	return errDoubt // no end
}

func unRunLength(out *bufio.Writer, data []byte) error {
	const end = 128
	for len(data) > 0 {
		length := int(data[0])
		data = data[1:]
		var run []byte
		switch {
		case length == end:
			return nil
		case length < end && length < len(data):
			run, data = data[:length+1], data[length+1:]
		case length > end && len(data) > 0:
			run, data = bytes.Repeat(data[:1], 257-length), data[1:]
		default:
			return errDoubt
		}
		if _, err := out.Write(run); err != nil {
			return err
		}
	}
	return nil
}
