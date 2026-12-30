package verify

import (
	"bytes"
	"iter"
)

// markWindow is how many bytes at the end of a file are enough for all programs to find the last mark.
const markWindow = 1024

// checkSearch wants a program that searches the file to find what the tables say. Programs do so at the
// first thing that they do not understand. They look for "12 0 obj" and "trailer <<" everywhere, also
// inside of strings, comments and streams. Such words are not there by chance: packed data of 50 MB has
// them once in 100,000 files.
func (w *walk) checkSearch() error {
	last := bytes.LastIndex(w.data, []byte("startxref"))
	if last != w.mark || len(w.data)-last > markWindow {
		return errDoubt
	}
	objects, trailers := 0, 0
	for place := range places(w.data, "obj") {
		if hasNumbers(w.data[:place]) {
			objects++
		}
	}
	for place := range places(w.data, "trailer") {
		if hasDictionary(w.data[place+len("trailer"):]) {
			trailers++
		}
	}
	if objects != w.numbered || trailers != w.trailers {
		return errDoubt
	}
	return nil
}

// places are where the word is in the data.
func places(data []byte, word string) iter.Seq[int] {
	return func(yield func(int) bool) {
		for start := 0; ; start += len(word) {
			next := bytes.Index(data[start:], []byte(word))
			if start += next; next < 0 || !yield(start) {
				return
			}
		}
	}
}

// isGap is isSpace for every program: PDFium takes the bytes 80 and FF for spaces too.
func isGap(c byte) bool { return isSpace(c) || c == 0x80 || c == 0xFF }

// hasNumbers tells whether the data ends with two numbers and what may lie between and behind them. A line
// that could end with a comment counts as well.
func hasNumbers(data []byte) bool {
	for range 2 {
		end := len(data)
		for end > 0 && isGap(data[end-1]) {
			end--
		}
		gap := data[end:]
		if data = data[:end]; len(gap) == 0 {
			return false
		}
		if bytes.ContainsAny(gap, "\r\n") && bytes.IndexByte(data[bytes.LastIndexAny(data, "\r\n")+1:], '%') >= 0 {
			return true
		}
		for end > 0 && data[end-1] >= '0' && data[end-1] <= '9' {
			end--
		}
		if end == len(data) {
			return false
		}
		data = data[:end]
	}
	return true
}

func hasDictionary(data []byte) bool {
	for len(data) > 0 && isGap(data[0]) {
		data = data[1:]
	}
	return bytes.HasPrefix(data, []byte("<<")) || bytes.HasPrefix(data, []byte("%"))
}
