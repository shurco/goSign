package verify

import (
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"

	"github.com/digitorus/pdf"
)

const (
	maxObjects    = 200_000   // objects that are compared, and nodes of a tree
	maxReferences = 1_000_000 // entries of a cross-reference table: the library makes 32 bytes of each
	maxSignatures = 50        // each one hashes the file again
	maxRevisions  = 100
)

// source is a file in memory. Reading it fails when the time is over: the library knows no context, and
// a small file can unpack to many gigabytes. What it returns after that is not a result.
type source struct {
	ctx  context.Context
	data []byte
}

func (s *source) ReadAt(p []byte, offset int64) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return bytes.NewReader(s.data).ReadAt(p, offset)
}

// open reads the first bytes of the file as a file of their own: the revision that ends there.
func (s *source) open(end int) (*pdf.Reader, error) {
	reader, err := pdf.NewReader(io.NewSectionReader(s, 0, int64(end)), int64(end))
	if err != nil {
		return nil, err
	}
	if len(reader.Xref()) > maxReferences {
		return nil, ErrTooLarge
	}
	return reader, nil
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
func (s *source) lost(current *pdf.Reader, present []pdf.Value) ([]pdf.Value, error) {
	known := map[string]bool{}
	for _, signature := range present {
		known[signature.Key("Contents").RawString()] = true
	}
	var found []pdf.Value
	add := func(all []pdf.Value) {
		for _, signature := range all {
			if contents := signature.Key("Contents").RawString(); !known[contents] {
				known[contents] = true
				found = append(found, signature)
			}
		}
	}
	certification := func(reader *pdf.Reader) []pdf.Value {
		if v := reader.Trailer().Key("Root").Key("Perms").Key("DocMDP"); isSignature(v) {
			return []pdf.Value{v}
		}
		return nil
	}

	if current != nil {
		add(certification(current))
	}
	ends := s.signedRevisions()
	if len(ends) > maxRevisions {
		return nil, ErrTooLarge
	}
	for _, end := range ends {
		revision, err := s.open(end)
		if errors.Is(err, ErrTooLarge) {
			return nil, err
		}
		if err != nil {
			continue // the first part of a linearized file, or a marker inside a stream
		}
		old, err := signatures(revision)
		if err != nil {
			return nil, err
		}
		for _, signature := range append(old, certification(revision)...) {
			// Without a range it signs nothing, for example a form that is prepared for signing.
			if _, err := covered(s.data, signature); err == nil {
				add([]pdf.Value{signature})
			}
		}
	}
	if len(present)+len(found) > maxSignatures {
		return nil, ErrTooLarge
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

// pages counts the pages in the tree of the catalog.
func pages(reader *pdf.Reader) (int, error) {
	count := 0
	seen := map[pdf.Ptr]bool{}
	stack := []pdf.Value{reader.Trailer().Key("Root").Key("Pages")}
	for len(stack) > 0 {
		page := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if ptr := page.GetPtr(); page.Kind() != pdf.Dict || seen[ptr] || len(seen) > maxObjects {
			return 0, errDoubt
		}
		seen[page.GetPtr()] = true
		kids := page.Key("Kids")
		if kids.IsNull() {
			count++
			continue
		}
		for i := range kids.Len() {
			stack = append(stack, kids.Index(i))
		}
	}
	return count, nil
}
