package testpdf

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// packedObject is an object inside of an object stream.
type packedObject struct {
	number int
	text   string
}

// objectStream packs objects (ISO 32000-1, 7.5.7).
func objectStream(objects []packedObject) string {
	var list, content strings.Builder
	for _, object := range objects {
		fmt.Fprintf(&list, "%d %d ", object.number, content.Len())
		content.WriteString(object.text + " ")
	}
	return Stream(fmt.Sprintf("/Type /ObjStm /N %d /First %d", len(objects), list.Len()), list.String()+content.String())
}

// The numbers in the file of Packed.
const (
	packedPage    = 4
	packedStream  = 10
	packedContent = 5
)

var packedObjects = []packedObject{
	{1, "<< /Type /Catalog /Pages 2 0 R >>"},
	{2, "<< /Type /Pages /Count 1 /Kids [4 0 R] >>"},
	{3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"},
	{packedPage, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 5 0 R /Resources 6 0 R >>"},
	{6, "<< /Font << /F1 3 0 R >> >>"},
}

// Packed is a PDF 1.5 file of one page, whose objects lie in an object stream.
func Packed() []byte {
	u := streamUpdate{out: []byte("%PDF-1.5\n")}
	u.entry(0, 0, 0, 0)
	u.write(packedContent, Stream("", Line(72, 700, "Contract")))
	u.write(packedStream, objectStream(packedObjects))
	for i, object := range packedObjects {
		u.entry(object.number, 2, packedStream, i)
	}
	return u.finish("/Root 1 0 R")
}

// PackedAttacks are Attacks for files whose tables are streams. The first page has one content stream.
func PackedAttacks(t testing.TB, signed []byte) map[string][]byte {
	t.Helper()

	f := openSigned(t, signed)
	page := f.reader.Trailer().Key("Root").Key("Pages").Key("Kids").Index(0)
	number := int(page.GetPtr().GetID())
	content := fmt.Sprintf("/Contents %d 0 R", page.Key("Contents").GetPtr().GetID())
	stream, hidden := int(f.size), int(f.size)+1
	forged := swap(t, Dictionary(page), content, fmt.Sprintf("/Contents %d 0 R", hidden))
	trailer := fmt.Sprintf("/Root %d 0 R /Prev %d", f.root, f.reader.XrefInformation.StartPos)
	update := func() streamUpdate {
		u := streamUpdate{out: slices.Clone(signed), first: int(f.size) + 2}
		u.write(hidden, Stream("", Line(72, 700, "Forged contract")))
		return u
	}

	// PDFium counts nine bytes for a column, other programs do not know this entry. The bytes are made so
	// that the first see the forged page and the others the true one.
	twoReadings := update()
	twoReadings.write(stream, predicted(number, "  "+Dictionary(page), forged))
	twoReadings.entry(number, 2, stream, 0)
	attacks := map[string][]byte{"predictor": twoReadings.finish(trailer)}

	if number == packedPage {
		// The object stream is written again, with the page twice. One program looks for the number and takes
		// the first, which is the true page. Another one goes by the place that the old table tells.
		objects := slices.Clone(packedObjects)
		objects[0], objects[3] = objects[3], packedObject{packedPage, strings.Replace(objects[3].text, "/Contents 5 0 R", fmt.Sprintf("/Contents %d 0 R", hidden), 1)}
		rewritten := update()
		rewritten.write(packedStream, objectStream(objects))
		attacks["object_stream_rewritten"] = rewritten.finish(trailer)
	}
	return attacks
}

// predicted is an object stream with one object, for which programs see different texts.
func predicted(number int, truth, forged string) string {
	const columns = 300
	row := func(text string) []byte { return fmt.Appendf(nil, "%-*s", columns, text) }
	list, seen, hidden := row(fmt.Sprintf("%d %d ", number, columns+2)), row(truth), row(forged)
	rows := slices.Concat([]byte{2}, list, []byte{2}, make([]byte, columns), []byte{2}, hidden)
	for i := range columns {
		rows[2+columns+i] = seen[i] - hidden[i] - list[i]
	}
	return Stream(fmt.Sprintf("/Type /ObjStm /N 1 /First %d /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns %d /Colors 9 >>",
		columns, columns), deflated(string(rows), "", 0, ""))
}

// Bombs are small files that unpack to many times their size, or make a library print a line for a few bytes. All
// of them ask for more than a server has.
func Bombs() map[string][]byte {
	const megabyte = 1 << 20
	flate := "/Filter /FlateDecode"
	unknown := streamUpdate{out: []byte("%PDF-1.5\n")}
	unknown.write(1, "<< /Type /Catalog >>")
	unknown.entry(2, 3, 0, 0) // there are kinds from 0 to 2
	return map[string][]byte{
		"two filters": PackedText("/Filter [/FlateDecode /FlateDecode]", deflated(deflated("1 0 (", "a", 64*megabyte, ")"), "", 0, "")),
		"text":        PackedText(flate, deflated("1 0 (", "a", 64*megabyte, ")")),
		"spaces":      PackedText(flate, deflated("1 0 ", " ", 64*megabyte, "<< >>")),
		// Two bytes are an array, which takes a thousand in memory.
		"arrays":          PackedText(flate, deflated("1 0 [", "[]", megabyte, "]")),
		"plain arrays":    File{Catalog: "/X [" + strings.Repeat("[]", megabyte) + "]", Pages: []Page{{W: 612, H: 792}}}.Build(),
		"trailer":         File{Trailer: "/X [" + strings.Repeat("[]", megabyte) + "]", Pages: []Page{{W: 612, H: 792}}}.Build(),
		"unknown entries": unknown.finish("/Root 1 0 R"),
		"highest number":  bytes.Replace(Build(Page{W: 612, H: 792}), []byte("xref\n0 "), []byte("xref\n8388606 1\n0000000009 00000 n \n0 "), 1),
	}
}

// PackedText is a file whose object 1 is this text in an object stream. It has no pages. The content begins
// with "1 0 ", the list of the stream.
func PackedText(filter, content string) []byte {
	u := streamUpdate{out: []byte("%PDF-1.5\n")}
	u.write(2, Stream("/Type /ObjStm /N 1 /First 4 "+filter, content))
	u.entry(1, 2, 2, 0)
	return u.finish("/Root 1 0 R")
}

// deflated packs a text that is repeated, with another one before and after it.
func deflated(before, text string, count int, after string) string {
	var out bytes.Buffer
	w := zlib.NewWriter(&out)
	_, _ = w.Write([]byte(before)) // a buffer has no errors
	const atOnce = 1 << 12
	block := bytes.Repeat([]byte(text), atOnce)
	for ; count > 0; count -= atOnce {
		_, _ = w.Write(block[:len(text)*min(count, atOnce)])
	}
	_, _ = w.Write([]byte(after))
	_ = w.Close()
	return out.String()
}

// streamUpdate writes objects and a table that is a stream.
type streamUpdate struct {
	out            []byte
	index, entries []byte
	first          int // the lowest number that the table may have
}

func (u *streamUpdate) write(number int, object string) {
	u.entry(number, 1, len(u.out), 0)
	u.out = fmt.Appendf(u.out, "%d 0 obj\n%s\nendobj\n", number, object)
}

// entry is a kind and two numbers (ISO 32000-1, table 18).
func (u *streamUpdate) entry(number int, kind byte, second, third int) {
	u.first = max(u.first, number+1)
	u.index = fmt.Appendf(u.index, "%d 1 ", number)
	u.entries = append(binary.BigEndian.AppendUint32(append(u.entries, kind), uint32(second)), byte(third))
}

func (u *streamUpdate) finish(trailer string) []byte {
	start, number := len(u.out), u.first
	u.entry(number, 1, start, 0)
	table := Stream(fmt.Sprintf("/Type /XRef /Size %d /W [1 4 1] /Index [%s] %s", u.first, u.index, trailer), string(u.entries))
	return fmt.Appendf(u.out, "%d 0 obj\n%s\nendobj\nstartxref\n%d\n%%%%EOF\n", number, table, start)
}
