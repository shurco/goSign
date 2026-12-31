package engine

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
)

// PDFium has no functions for the dictionaries behind the checks in content.go. This reader takes a file as PDFium
// saves it: all objects one after the other and none inside a stream, no # in ordinary names, the /Length of every
// stream as a number. Anything else is an error. What it keeps does not grow with the size of an object.

const (
	maxDepth = 500 // of dictionaries and arrays in each other
	maxWord  = 128 // bytes of a name or a number, the rest is cut
)

var errFormat = errors.New("the file is not written as expected")

type kind int

const (
	other kind = iota
	name
	number
	reference
	array
	dictionary
)

// value is an object as far as the checks need it.
type value struct {
	kind    kind
	name    string
	number  int              // the object, if the value is a reference
	empty   bool             // an array without entries
	entries map[string]value // of a dictionary: the keys in keptKeys
	suspect bool             // a dictionary with a key of nameableKeys
	plain   bool             // a dictionary with a string, a number or the like as a value
}

func (v value) has(key string) bool {
	_, ok := v.entries[key]
	return ok
}

type objectReader struct {
	in *bufio.Reader

	// entry is called for every entry of a dictionary or an array, which has no key, object for every object and for the trailer, which is 0.
	entry  func(d *value, key string, v value)
	object func(id int, v value, stream bool)
}

// read goes through the file until the trailer.
func (r objectReader) read() error {
	var before, last string
	for {
		word, err := r.word()
		if err != nil {
			return err
		}
		switch word {
		case "":
			return errFormat
		case "trailer":
			trailer, err := r.value(0)
			if err == nil {
				r.object(0, trailer, false)
			}
			return err
		case "obj":
			id, err := strconv.Atoi(before)
			if err != nil {
				return errFormat
			}
			if err := r.readObject(id); err != nil {
				return err
			}
		}
		before, last = last, word
	}
}

func (r objectReader) readObject(id int) error {
	v, err := r.value(0)
	if err != nil {
		return err
	}
	word, err := r.word()
	if err != nil {
		return err
	}
	if word == "stream" {
		length := v.entries["Length"]
		if length.kind != number {
			return errFormat
		}
		if _, err := r.in.ReadString('\n'); err != nil {
			return err
		}
		if _, err := r.in.Discard(length.number); err != nil {
			return err
		}
		if end, err := r.word(); err != nil || end != "endstream" {
			return errFormat
		}
	}
	r.object(id, v, word == "stream")
	return nil
}

func (r objectReader) value(depth int) (value, error) {
	if depth > maxDepth {
		return value{}, errFormat
	}
	first, err := r.next()
	if err != nil {
		return value{}, err
	}
	switch first {
	case '/':
		_, _ = r.in.Discard(1)
		word, err := r.letters()
		return value{kind: name, name: word}, err
	case '(':
		return value{}, r.skipString()
	case '[':
		return r.array(depth)
	case '<':
		start, err := r.in.Peek(2)
		if err != nil {
			return value{}, err
		}
		if string(start) == "<<" {
			return r.dictionary(depth)
		}
		_, err = r.in.ReadSlice('>')
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = r.in.ReadSlice('>')
		}
		return value{}, err
	}
	return r.plain()
}

// plain is a number, a reference, true, false or null.
func (r objectReader) plain() (value, error) {
	word, err := r.word()
	if err != nil || word == "" {
		return value{}, errors.Join(err, errFormat)
	}
	n, err := strconv.Atoi(word)
	if err != nil {
		return value{}, nil //nolint:nilerr // true, null or 1.5
	}
	// "7 0 R" has at most 2 + 10 + 2 bytes after the 7.
	ahead, err := r.in.Peek(16)
	if err != nil && !errors.Is(err, io.EOF) {
		return value{}, err
	}
	generation, rest, _ := strings.Cut(strings.TrimLeft(string(ahead), " "), " ")
	if !isNumber(generation) || !strings.HasPrefix(rest, "R") {
		return value{kind: number, number: n}, nil
	}
	for range 2 {
		if _, err := r.word(); err != nil {
			return value{}, err
		}
	}
	return value{kind: reference, number: n}, nil
}

func (r objectReader) array(depth int) (value, error) {
	_, _ = r.in.Discard(1)
	v := value{kind: array, empty: true}
	for {
		first, err := r.next()
		if err != nil {
			return value{}, err
		}
		if first == ']' {
			_, _ = r.in.Discard(1)
			return v, nil
		}
		v.empty = false
		child, err := r.value(depth + 1)
		if err != nil {
			return value{}, err
		}
		r.entry(&v, "", child)
	}
}

func (r objectReader) dictionary(depth int) (value, error) {
	_, _ = r.in.Discard(2)
	v := value{kind: dictionary}
	for {
		first, err := r.next()
		if err != nil {
			return value{}, err
		}
		_, _ = r.in.Discard(1)
		if first == '>' {
			if last, err := r.in.ReadByte(); err != nil || last != '>' {
				return value{}, errFormat
			}
			return v, nil
		}
		if first != '/' {
			return value{}, errFormat
		}
		key, err := r.letters()
		if err != nil {
			return value{}, err
		}
		child, err := r.value(depth + 1)
		if err != nil {
			return value{}, err
		}
		r.entry(&v, key, child)
	}
}

func (r objectReader) skipString() error {
	open := 0
	for {
		c, err := r.in.ReadByte()
		if err != nil {
			return err
		}
		switch c {
		case '\\':
			_, err = r.in.ReadByte()
		case '(':
			open++
		case ')':
			open--
		}
		if err != nil || open == 0 {
			return err
		}
	}
}

func isNumber(word string) bool {
	_, err := strconv.Atoi(word)
	return err == nil
}

func isSpace(c byte) bool { return strings.IndexByte(" \t\r\n\f\x00", c) >= 0 }

func isDelimiter(c byte) bool { return strings.IndexByte("()<>[]{}/%", c) >= 0 }

// next skips white space and comments and returns the byte after them without reading it.
func (r objectReader) next() (byte, error) {
	for comment := false; ; {
		c, err := r.in.ReadByte()
		if err != nil {
			return 0, err
		}
		switch {
		case comment:
			comment = c != '\r' && c != '\n'
		case c == '%':
			comment = true
		case !isSpace(c):
			return c, r.in.UnreadByte()
		}
	}
}

// word is a run of ordinary characters after white space. It is empty before a delimiter.
func (r objectReader) word() (string, error) {
	if _, err := r.next(); err != nil {
		return "", err
	}
	return r.letters()
}

func (r objectReader) letters() (string, error) {
	var word []byte
	for {
		c, err := r.in.ReadByte()
		if err != nil {
			return "", err
		}
		if isSpace(c) || isDelimiter(c) {
			return string(word), r.in.UnreadByte()
		}
		if len(word) < maxWord {
			word = append(word, c)
		}
	}
}
