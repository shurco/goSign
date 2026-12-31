package testpdf

import (
	"bytes"
	"html"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Word is a word on a page. Pages count from 0, X and Y from the top left corner of the page as it is seen, in points.
type Word struct {
	Page       int
	Text       string
	X, Y, W, H float64
}

// Text is what a person can read in a PDF.
func Text(t testing.TB, pdf []byte) string {
	t.Helper()
	return pdftotext(t, pdf)
}

var bboxTag = regexp.MustCompile(`<page |<word xMin="([^"]+)" yMin="([^"]+)" xMax="([^"]+)" yMax="([^"]+)">(.*)</word>`)

// Words are the words of a PDF with their places.
func Words(t testing.TB, pdf []byte) []Word {
	t.Helper()
	page := -1
	var words []Word
	for _, tag := range bboxTag.FindAllStringSubmatch(pdftotext(t, pdf, "-bbox", "-cropbox"), -1) {
		if tag[0] == "<page " {
			page++
			continue
		}
		var box [4]float64
		for i := range box {
			side, err := strconv.ParseFloat(tag[i+1], 64)
			if err != nil {
				t.Fatalf("pdftotext: %v", err)
			}
			box[i] = side
		}
		words = append(words, Word{Page: page, Text: html.UnescapeString(tag[5]), X: box[0], Y: box[1], W: box[2] - box[0], H: box[3] - box[1]})
	}
	return words
}

func pdftotext(t testing.TB, pdf []byte, args ...string) string {
	t.Helper()
	return poppler(t, "pdftotext", pdf, append(args, "-", "-")...)
}

// poppler runs one of its programs, which gets the file on its standard input. Without poppler the test is skipped,
// in CI it fails.
func poppler(t testing.TB, program string, pdf []byte, args ...string) string {
	t.Helper()
	path, err := exec.LookPath(program)
	if err != nil && os.Getenv("CI") != "true" {
		t.Skip(program + " not found")
	}
	var problems strings.Builder
	cmd := exec.CommandContext(t.Context(), path, args...)
	cmd.Stdin = bytes.NewReader(pdf)
	cmd.Stderr = &problems
	text, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v %s", program, err, problems.String())
	}
	return string(text)
}
