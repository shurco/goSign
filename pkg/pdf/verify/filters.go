package verify

import (
	"strconv"
	"strings"
)

// filter is one step of unpacking a stream.
type filter struct {
	name      string
	predictor int
	bits      int // of a sample for the predictor
	row       int // the bytes of a row for the predictor
	early     int // 1 if the codes of LZW get longer one code too early, as they do by default
}

// The filters by their names. The short ones are for the pictures inside of a page, but all programs know
// them everywhere. A picture has a format of its own, which nothing here reads.
var filterNames = map[string]string{
	"/FlateDecode": "Flate", "/Fl": "Flate", "/LZWDecode": "LZW", "/LZW": "LZW", "/RunLengthDecode": "RunLength", "/RL": "RunLength",
	"/ASCII85Decode": "ASCII85", "/A85": "ASCII85", "/ASCIIHexDecode": "ASCIIHex", "/AHx": "ASCIIHex",
	"/DCTDecode": "picture", "/DCT": "picture", "/JPXDecode": "picture", "/JBIG2Decode": "picture", "/CCITTFaxDecode": "picture", "/CCF": "picture",
}

// filters reads how a stream is packed.
func (r *revision) filters(stream map[string]node) ([]filter, error) {
	// Some programs know /DP as a short name of /DecodeParms. With /F the data is in another file, which
	// nobody signed.
	for _, key := range []string{"F", "DP"} {
		if _, ok := stream[key]; ok {
			return nil, errDoubt
		}
	}
	names, inArray, err := r.values(stream, "Filter")
	if err != nil {
		return nil, err
	}
	all, alsoInArray, err := r.values(stream, "DecodeParms")
	if err != nil || len(all) > 0 && len(all) != len(names) {
		return nil, errDoubt
	}
	filters := make([]filter, len(names))
	for i, name := range names {
		known, ok := filterNames[name]
		if !ok {
			return nil, errDoubt
		}
		filters[i] = filter{name: known, early: 1}
		if len(all) == 0 || all[i] == "null" {
			continue
		}
		if inArray != alsoInArray {
			return nil, errDoubt // some programs could leave the parameters out
		}
		if filters[i], err = r.parameters(known, all[i]); err != nil {
			return nil, err
		}
	}
	return filters, nil
}

// parameters reads those that change the bytes of a filter.
func (r *revision) parameters(name, text string) (filter, error) {
	s, value, err := r.direct(text)
	if err != nil || value.entries == nil {
		return filter{}, errDoubt
	}
	numbers := map[string]int{"Predictor": 1, "Columns": 1, "Colors": 1, "BitsPerComponent": 8, "EarlyChange": 1}
	for key := range numbers {
		written, ok := value.entries[key]
		if !ok || name == "picture" {
			continue
		}
		s, number, err := r.direct(s.text(written))
		if err != nil {
			return filter{}, err
		}
		if numbers[key], ok = s.integer(number); !ok {
			return filter{}, errDoubt
		}
	}
	found := filter{name: name, predictor: numbers["Predictor"], bits: numbers["BitsPerComponent"], early: numbers["EarlyChange"]}
	bits := numbers["Colors"] * numbers["BitsPerComponent"]
	found.row = (bits*numbers["Columns"] + 7) / 8
	if found.early > 1 || found.predictor > 15 || found.predictor > 2 && found.predictor < 10 || bits > 32*16 || found.row == 0 {
		return filter{}, errDoubt
	}
	return found, nil
}

// values returns the values of an entry as they are written, and whether they lie in an array.
func (r *revision) values(stream map[string]node, key string) (found []string, inArray bool, err error) {
	written, ok := stream[key]
	if !ok {
		return nil, false, nil
	}
	s, value, err := r.direct(r.text(written))
	if err != nil {
		return nil, false, err
	}
	if !strings.HasPrefix(s.text(value), "[") {
		return []string{s.text(value)}, false, nil
	}
	for _, item := range value.items {
		s, value, err := r.direct(s.text(item))
		if err != nil {
			return nil, false, err
		}
		found = append(found, s.text(value))
	}
	return found, true, nil
}

// direct reads a value, or the one behind it if it is a reference.
func (r *revision) direct(text string) (scanner, node, error) {
	if found := reference.FindStringSubmatch(text); found != nil {
		number, _ := strconv.ParseUint(found[1], 10, 32) // the scanner has checked it
		object, err := r.reader.GetObject(uint32(number))
		if err != nil {
			return scanner{}, node{}, errDoubt
		}
		text = object.String()
	}
	s := scanner{data: []byte(text)}
	value, err := s.value()
	return s, value, err
}
