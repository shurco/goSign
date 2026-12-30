package verify

import (
	"bytes"
	"context"
	"regexp"

	"github.com/digitorus/pdf"

	"github.com/shurco/gosign/pkg/pdf/engine"
)

const (
	maxObjects    = 200_000   // objects that are compared, and nodes of a tree
	maxReferences = 1_000_000 // highest number of an object: the library makes 32 bytes for each
	maxSignatures = 50        // each one hashes the file again
	maxRevisions  = 100
)

// source is a file in memory. What the library reads from it goes through a meter. That stops when the
// time is over, because the library knows no context, or when the file asks for too much. What the
// library returns after that is not a result.
type source struct {
	ctx      context.Context
	data     []byte
	refused  bool
	left     int                 // of maxParsed
	readers  map[int]*pdf.Reader // of the revisions, by their end
	packed   map[int]int         // the weight of the objects in a stream, by the place of its dictionary
	unpacked int                 // bytes of all these streams
	looks    map[int]engine.Look // of the pages as they are now
	whole    *whole
	unsound  error // why there is no whole
}

func newSource(ctx context.Context, data []byte) *source {
	return &source{ctx: ctx, data: data, left: maxParsed,
		readers: map[int]*pdf.Reader{}, packed: map[int]int{}, looks: map[int]engine.Look{}}
}

// open reads the first bytes of the file as a file of their own: the revision that ends there. It does so
// once, because every reader keeps the objects that it has read.
func (s *source) open(end int) (*pdf.Reader, error) {
	if reader := s.readers[end]; reader != nil {
		return reader, nil
	}
	reader, err := pdf.NewReader(s.meter(end), int64(end))
	if err == nil {
		s.readers[end] = reader
	}
	return reader, err
}

// signatures are the signatures in the fields of a form.
func signatures(reader *pdf.Reader) ([]pdf.Value, error) {
	var (
		found []pdf.Value
		seen  = map[pdf.Ptr]bool{}
		stack = []pdf.Value{reader.Trailer().Key("Root").Key("AcroForm").Key("Fields")}
	)
	for visited := 0; len(stack) > 0; visited++ {
		fields := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited += fields.Len(); visited > maxObjects {
			return nil, ErrTooLarge
		}
		for i := range fields.Len() {
			field := fields.Index(i)
			if ptr := field.GetPtr(); ptr != fields.GetPtr() {
				if seen[ptr] {
					continue
				}
				seen[ptr] = true
			}
			if value := field.Key("V"); isSignature(value) {
				found = append(found, value)
			}
			if kids := field.Key("Kids"); kids.Len() > 0 {
				stack = append(stack, kids)
			}
		}
	}
	if len(found) > maxSignatures {
		return nil, ErrTooLarge
	}
	return found, nil
}

func isSignature(v pdf.Value) bool {
	if v.Kind() != pdf.Dict {
		return false
	}
	kind := v.Key("Type").Name()
	return kind == "Sig" || kind == "DocTimeStamp" || !v.Key("Filter").IsNull() && !v.Key("Contents").IsNull()
}

// lost are the signatures that the form of the file no longer has: a later revision removed them, or
// they are only in the permissions of the catalog. Without them such a file would look unsigned.
func (s *source) lost(current *pdf.Reader, present []pdf.Value, check func(pdf.Value) Signature) ([]Signature, error) {
	known := map[string]bool{}
	for _, signature := range present {
		known[signature.Key("Contents").RawString()] = true
	}
	var found []Signature
	add := func(signature pdf.Value) error {
		contents := signature.Key("Contents").RawString()
		if known[contents] {
			return nil
		}
		if len(known) == maxSignatures {
			return ErrTooLarge
		}
		known[contents] = true
		found = append(found, check(signature))
		return nil
	}
	certification := func(reader *pdf.Reader) []pdf.Value {
		if v := reader.Trailer().Key("Root").Key("Perms").Key("DocMDP"); isSignature(v) {
			return []pdf.Value{v}
		}
		return nil
	}

	if current != nil {
		for _, signature := range certification(current) {
			if err := add(signature); err != nil {
				return nil, err
			}
		}
	}
	ends := s.signedRevisions()
	if len(ends) > maxRevisions {
		return nil, ErrTooLarge
	}
	for _, end := range ends {
		revision, err := s.open(end)
		if err != nil {
			continue // the first part of a linearized file, or a marker inside a stream
		}
		old, err := signatures(revision)
		if err != nil {
			return nil, err
		}
		for _, signature := range append(old, certification(revision)...) {
			// Without a range it signs nothing, for example a form that is prepared for signing.
			if _, err := covered(s.data, signature); err != nil {
				continue
			}
			if err := add(signature); err != nil {
				return nil, err
			}
		}
	}
	return found, nil
}

var endOfFile = []byte("%%EOF")

// signedRevisions are the ends of the earlier revisions that wrote a signature.
func (s *source) signedRevisions() []int {
	var ends []int
	for start := 0; ; {
		length := bytes.Index(s.data[start:], endOfFile)
		if length < 0 {
			return ends
		}
		end := start + length + len(endOfFile)
		if bytes.Contains(s.data[start:end], []byte("ByteRange")) {
			ends = append(ends, end)
		}
		start = end
	}
}

var filledRange = regexp.MustCompile(`/ByteRange\s*\[\s*0\s+[1-9]\d*\s+[1-9]\d*\s+[1-9]\d*\s*\]`)

// hasBrokenSignature tells whether a file without a signature has the remains of one. One wrong byte in
// its object or in the last table is enough. The rights that Adobe gave to forms for its Reader look
// like a signature too, but nobody signed anything with them.
func (s *source) hasBrokenSignature(reader *pdf.Reader) bool {
	if reader != nil {
		permissions := reader.Trailer().Key("Root").Key("Perms")
		if !permissions.Key("UR").IsNull() || !permissions.Key("UR3").IsNull() {
			return false
		}
	}
	return filledRange.Match(s.data)
}

// pages are the pages in the tree of the catalog, in the order of the file.
func pages(reader *pdf.Reader) ([]pdf.Value, error) {
	var found []pdf.Value
	seen := map[pdf.Ptr]bool{}
	stack := []pdf.Value{reader.Trailer().Key("Root").Key("Pages")}
	for len(stack) > 0 {
		page := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		kids := page.Key("Kids")
		if page.Kind() != pdf.Dict || seen[page.GetPtr()] || len(seen)+len(stack)+kids.Len() > maxObjects {
			return nil, errDoubt
		}
		seen[page.GetPtr()] = true
		if kids.IsNull() {
			found = append(found, page)
			continue
		}
		for i := kids.Len() - 1; i >= 0; i-- {
			stack = append(stack, kids.Index(i))
		}
	}
	return found, nil
}
