package testpdf

import (
	"bytes"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/digitorus/pdf"
)

// changesPicture are the attacks of Attacks and PackedAttacks that change what PDFium draws. The others
// change only the bytes: PDFium still shows the signed file, another program may not.
var changesPicture = []string{
	"page_replaced_after_approval", "page_replaced_after_certification", "reference_wraps", "shifted_byte_range",
	"two_xref_tables", "predictor", "object_stream_rewritten",
}

// Attacks are forged copies of a signed file, by name. None of them may count as valid. The file needs a
// table of objects that is no stream, and its first page needs one content stream and 612 points. For a certified file
// the first name is page_replaced_after_certification, for any other page_replaced_after_approval.
//
// The ideas are described at https://pdf-insecurity.org: incremental saving, signature wrapping and
// the shadow attacks. The files are made here, none is taken from there.
func Attacks(t testing.TB, signed []byte) map[string][]byte {
	t.Helper()

	f := openSigned(t, signed)
	page := f.reader.Trailer().Key("Root").Key("Pages").Key("Kids").Index(0)
	content := page.Key("Contents").GetPtr().GetID()
	forged := Stream("", Line(72, 700, "Forged contract"))

	replaced := "page_replaced_after_approval"
	if !f.reader.Trailer().Key("Root").Key("Perms").Key("DocMDP").IsNull() {
		replaced = "page_replaced_after_certification"
	}
	catalog := f.reader.Trailer().Key("Root")
	contents := fmt.Sprintf("/Contents %d 0 R", content)
	root := fmt.Sprintf("/Root %d 0 R", f.root)
	return map[string][]byte{
		// A reference for programs with 64 bits, that others cut to 32: they find the old object, or none.
		"reference_wraps": Update(t, signed, map[uint32]string{
			page.GetPtr().GetID(): swap(t, Dictionary(page), contents, fmt.Sprintf("/Contents %d 0 R", 1<<32+int64(content))),
		}, ""),
		// The same for the width of the page.
		"number_wraps": Update(t, signed, map[uint32]string{
			page.GetPtr().GetID(): swap(t, Dictionary(page), "/MediaBox [0 0 612 ", "/MediaBox [0 0 18446744073709552228 "),
		}, ""),
		// The same for the catalog. A program that does not find it searches the file for objects, and there
		// is a forged one inside of an allowed stream.
		"root_wraps": []byte(swap(t, string(Update(t, signed, map[uint32]string{
			f.root:         strings.TrimSuffix(Dictionary(catalog), ">>") + fmt.Sprintf("/DSS << /Certs [%d 0 R] >> >>", f.size),
			uint32(f.size): Stream("", fmt.Sprintf("\n%d 0 obj\n%s\nendobj\n", content, forged)),
		}, "")), root, fmt.Sprintf("/Root %d 0 R", 1<<32+int64(f.root)))),
		// Incremental saving: the signed bytes stay, a new object takes the place of an old one.
		replaced: Update(t, signed, map[uint32]string{content: forged}, ""),
		// The same without a table, for programs that repair a damaged file.
		"bytes_after_eof": slices.Concat(signed, fmt.Appendf(nil, "%d 0 obj\n%s\nendobj\n", content, forged)),
		// Signature wrapping: the signed bytes after the signature move to the end, and the forged object
		// and its table lie in the gap between.
		"shifted_byte_range": f.wrap(t, content, forged),
		// The update has a table, which says nothing new, and a second one that only some programs read.
		"two_xref_tables": f.hybrid(t, content, forged),
		// A shadow attack: the update frees an object. What it showed or covered is gone, and a program
		// that skips free entries still sees the old file.
		"hidden_content": f.free(content),
		// The form and the permissions no longer have the signature, so the file looks unsigned.
		"signature_removed": Update(t, signed, map[uint32]string{f.root: Dictionary(catalog, "AcroForm", "Perms")}, ""),
	}
}

// swap changes the last place of a text.
func swap(t testing.TB, text, old, changed string) string {
	t.Helper()

	place := strings.LastIndex(text, old)
	if place < 0 {
		t.Fatalf("there is no %s", old)
	}
	return text[:place] + changed + text[place+len(old):]
}

// Update appends an incremental update with these objects (ISO 32000-1, 7.5.6). trailer has more
// entries of the trailer.
func Update(t testing.TB, file []byte, objects map[uint32]string, trailer string) []byte {
	t.Helper()

	f := openSigned(t, file)
	out := slices.Clone(file)
	table := map[uint32]int{}
	for _, number := range slices.Sorted(maps.Keys(objects)) {
		table[number] = len(out)
		out = fmt.Appendf(out, "%d 0 obj\n%s\nendobj\n", number, objects[number])
	}
	return f.finish(out, table, trailer)
}

type signedFile struct {
	data   []byte
	reader *pdf.Reader
	root   uint32
	size   int64
}

func openSigned(t testing.TB, data []byte) signedFile {
	t.Helper()

	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("read the file: %v", err)
	}
	return signedFile{data, reader, reader.Trailer().Key("Root").GetPtr().GetID(), reader.Trailer().Key("Size").Int64()}
}

// finish adds the table with the offsets of the objects, the trailer and the end.
func (f signedFile) finish(out []byte, table map[uint32]int, trailer string) []byte {
	start := len(out)
	size := f.size
	out = append(out, "xref\n"...)
	for _, number := range slices.Sorted(maps.Keys(table)) {
		out = fmt.Appendf(out, "%d 1\n%010d 00000 n \n", number, table[number])
		size = max(size, int64(number)+1)
	}
	return fmt.Appendf(out, "trailer\n<< /Size %d /Root %d 0 R /Prev %d %s >>\nstartxref\n%d\n%%%%EOF\n",
		size, f.root, f.reader.XrefInformation.StartPos, trailer, start)
}

// Dictionary writes a dictionary of a file again, without some of its entries.
func Dictionary(v pdf.Value, except ...string) string {
	var out strings.Builder
	for _, key := range v.Keys() {
		if slices.Contains(except, key) {
			continue
		}
		value := v.Key(key)
		if ptr := value.GetPtr(); ptr != v.GetPtr() {
			fmt.Fprintf(&out, "/%s %d %d R ", key, ptr.GetID(), ptr.GetGen())
		} else {
			fmt.Fprintf(&out, "/%s %s ", key, value)
		}
	}
	return "<< " + out.String() + " >>"
}

func (f signedFile) free(number uint32) []byte {
	out := slices.Clone(f.data)
	return fmt.Appendf(out, "xref\n%d 1\n0000000000 00001 f \ntrailer\n<< /Size %d /Root %d 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n",
		number, f.size, f.root, f.reader.XrefInformation.StartPos, len(f.data))
}

// hybrid adds a table for programs before PDF 1.5 and one that is a stream (ISO 32000-1, 7.5.8.4).
func (f signedFile) hybrid(t testing.TB, number uint32, forged string) []byte {
	t.Helper()

	out := slices.Clone(f.data)
	object := len(out)
	out = fmt.Appendf(out, "%d 0 obj\n%s\nendobj\n", number, forged)
	second := len(out)
	entry := string([]byte{1, byte(object >> 24), byte(object >> 16), byte(object >> 8), byte(object), 0})
	out = fmt.Appendf(out, "%d 0 obj\n%s\nendobj\n", f.size,
		Stream(fmt.Sprintf("/Type /XRef /Size %d /W [1 4 1] /Index [%d 1] /Root %d 0 R", f.size+1, number, f.root), entry))
	return f.finish(out, nil, fmt.Sprintf("/XRefStm %d", second))
}

var signedRange = regexp.MustCompile(`/ByteRange ?\[0 (\d+) (\d+) (\d+)\]`)

// wrap leaves the last signature true: it covers the same bytes, only at another place. The table lies
// where the moved end of the file expects it.
func (f signedFile) wrap(t testing.TB, number uint32, forged string) []byte {
	t.Helper()

	all := signedRange.FindAllSubmatch(f.data, -1)
	if len(all) == 0 {
		t.Fatal("the file has no signature")
	}
	var part [3]int
	for i := range part {
		part[i], _ = strconv.Atoi(string(all[len(all)-1][i+1]))
	}
	tail := f.data[part[1]:]
	table := int(f.reader.XrefInformation.StartPos)

	// The signature dictionary gets a second range, which wins, and ends early.
	inserted := func(moved int) []byte {
		out := slices.Clone(f.data[:part[1]])
		out = fmt.Appendf(out, " /ByteRange [0 %d %d %d] >>\nendobj\n", part[0], moved, part[2])
		object := len(out)
		out = fmt.Appendf(out, "%d 0 obj\n%s\nendobj\n", number, forged)
		if len(out) > table {
			t.Fatalf("the signature leaves %d bytes, the forged object needs %d", table-part[1], len(out)-part[1])
		}
		out = append(out, bytes.Repeat([]byte(" "), table-len(out))...)

		out = fmt.Appendf(out, "xref\n%d 1\n%010d 00000 n \n", number, object)
		list := func(objects []byte, start int) {
			for _, header := range objectStart.FindAllSubmatchIndex(objects, -1) {
				out = fmt.Appendf(out, "%s 1\n%010d 00000 n \n", objects[header[2]:header[3]], start+header[2])
			}
		}
		update := bytes.LastIndex(f.data[:part[0]], []byte("%%EOF"))
		list(f.data[update:part[0]], update)
		list(tail, moved) // what comes after the signature has moved
		previous := f.reader.Trailer().Key("Prev").Int64()
		return fmt.Appendf(out, "trailer\n<< /Size %d /Root %d 0 R /Prev %d >>\n", f.size, f.root, previous)
	}
	for moved := len(inserted(len(f.data))); ; moved++ {
		out := inserted(moved)
		if len(out) <= moved {
			out = append(out, bytes.Repeat([]byte(" "), moved-len(out))...)
			return append(out, tail...)
		}
	}
}

var objectStart = regexp.MustCompile(`(?m)^(\d+) 0 obj`)
