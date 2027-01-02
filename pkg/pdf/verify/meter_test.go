package verify

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/digitorus/pdf"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// Pieces of PDF, right and wrong. Mixed, they show where the library reads on although an object ends.
var pieces = []string{
	"[", "[", "[]", "]", "] ]", "<<", "<< /A", "<<>>", ">>", ">>", "/A", "/B", "/C#20", "/D#", "/", "7", "0", "+5", "-", "1.5", "R", "obj",
	"7 0 obj", "7 0 obj endobj", "7 0 obj 5 endobj", "[ 7 0 obj", "7 0 R", "null", "true", "(", ")", "(a)", "\\", "\\(", "<", ">", "<41>",
	"endobj", "stream\n", "stream\r", "<< /A [] >> stream\n", "[ << >> stream\n", "endstream", "%", "\n", "\r", "\x00", "{", "}", "x", "xref", "trailer",
}

// memory is the least that a value takes: 128 bytes for each one, and eight places for a new array or dictionary.
func memory(v pdf.Value) int {
	used := 0
	switch v.Kind() {
	case pdf.Array:
		used = 128 * max(8, v.Len())
		for i := range v.Len() {
			used += memory(v.Index(i))
		}
	case pdf.Dict, pdf.Stream:
		if keys := v.Keys(); len(keys) > 0 {
			used = 144 * max(8, len(keys))
			for _, key := range keys {
				used += memory(v.Key(key))
			}
		}
	case pdf.String:
		used = len(v.RawString())
	}
	return used
}

// The meter has to pay for everything that the library keeps, whatever the file says.
func TestMeter_Weight(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	read := 0
	for i := range 30_000 {
		var text strings.Builder
		for range 1 + random.Intn(60) {
			text.WriteString(pieces[random.Intn(len(pieces))] + [...]string{"", " ", " "}[random.Intn(3)])
		}
		var file []byte
		switch i % 3 {
		case 0:
			file = testpdf.PackedText("", "1 0 "+text.String())
		default:
			body := "%PDF-1.5\n" + [...]string{"", "1 0 obj "}[i%2] + text.String() + "\nendobj\n"
			file = fmt.Appendf(nil, "%sxref\n1 1\n%010d 00000 n \ntrailer\n<< /Size 2 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", body, len("%PDF-1.5\n"), len(body))
		}
		s := newSource(t.Context(), file)
		m := s.meter(len(file))
		reader, err := pdf.NewReader(m, int64(len(file)))
		if err != nil {
			continue // the meter can refuse what it does not understand
		}
		object, err := reader.GetObject(1)
		if err != nil || object.IsNull() {
			continue // damaged: the library keeps nothing
		}
		read++
		if used, paid := memory(object), maxParsed-m.left; used > paid {
			t.Fatalf("%q takes %d bytes, the meter counts %d", text.String(), used, paid)
		}
	}
	if read < 5000 {
		t.Errorf("the library could read %d objects, too few to show something", read)
	}
}

// The known gap saves time and changes nothing, from whatever place the library reads.
func TestWeigher_Gap(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	for range 2000 {
		var text strings.Builder
		for range 1 + random.Intn(20) {
			text.WriteString(pieces[random.Intn(len(pieces))] + strings.Repeat(" ", random.Intn(9)))
		}
		data := []byte(text.String())
		var known gap
		for range 20 {
			start := random.Intn(len(data) + 1)
			slow, fast := weigher{data: data, pos: start, left: maxParsed}, weigher{data: data, pos: start, left: maxParsed, gap: known}
			if a, b := slow.object(), fast.object(); a != b || slow.pos != fast.pos || slow.left != fast.left || slow.head != fast.head {
				t.Fatalf("%q from %d: %t %+v, without the gap %t %+v", data, start, b, fast, a, slow)
			}
			known = fast.gap
		}
	}
}
