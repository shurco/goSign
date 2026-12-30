package testpdf

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The numbers in a draft. Object 6 does not exist.
const (
	draftFont    = 3
	draftContent = 4
	draftPage    = 5
	draftMissing = 6
	draftSpare   = 7
	draftSize    = 8
)

// draft is a file of one page that is written object by object.
type draft struct {
	out     []byte
	objects map[int]int // the place of each one, the last if there are more
}

func newDraft() *draft { return &draft{out: []byte("%PDF-1.7\n"), objects: map[int]int{}} }

func (d *draft) write(number int, object string) int {
	place := len(d.out)
	d.objects[number] = place
	d.out = fmt.Appendf(d.out, "%d 0 obj\n%s\nendobj\n", number, object)
	return place
}

// contract writes the objects of a contract, some of them in another way.
func (d *draft) contract(other map[int]string) *draft {
	objects := map[int]string{
		1:            "<< /Type /Catalog /Pages 2 0 R >>",
		2:            "<< /Type /Pages /Count 1 /Kids [5 0 R] /Resources << /Font << /F1 3 0 R >> >> >>",
		draftFont:    "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		draftContent: Stream("", Line(72, 700, "Contract")),
		draftPage:    draftedPage("4 0 R"),
	}
	maps.Copy(objects, other)
	for _, number := range slices.Sorted(maps.Keys(objects)) {
		d.write(number, objects[number])
	}
	return d
}

func draftedPage(contents string) string {
	return "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents " + contents + " >>"
}

// table lists these objects. Its length depends only on their number and on the trailer.
func table(objects map[int]int, trailer string) string {
	var out strings.Builder
	out.WriteString("xref\n0 1\n0000000000 65535 f \n")
	for _, number := range slices.Sorted(maps.Keys(objects)) {
		fmt.Fprintf(&out, "%d 1\n%010d 00000 n \n", number, objects[number])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R %s >>\n", draftSize, trailer)
	return out.String()
}

// finish ends the file, or one of its revisions, with a table of these objects. It returns the place of the table.
func (d *draft) finish(objects map[int]int, trailer string) int {
	place := len(d.out)
	d.out = fmt.Appendf(d.out, "%sstartxref\n%d\n%%%%EOF\n", table(objects, trailer), place)
	return place
}

// linearized writes a file that has its first table behind the first object (ISO 32000-1, annex F). The
// table lists the content that is given, as number 4. It returns the place of the table.
func linearized(length int, content string) (*draft, int) {
	d := newDraft()
	d.write(draftSpare, fmt.Sprintf("<< /Linearized 1 /L %09d /H [1 1] /O 5 /E 1 /N 1 /T 1 >>", length))
	place := len(d.out)
	places := map[int]int{1: 0, 2: 0, draftFont: 0, draftContent: 0, draftPage: 0, draftSpare: 0}
	d.out = append(d.out, table(places, "")+"startxref\n0\n%%EOF\n"...)
	d.contract(map[int]string{draftContent: content})
	copy(d.out[place:], table(d.objects, ""))
	d.out = fmt.Appendf(d.out, "startxref\n%d\n%%%%EOF\n", place)
	return d, place
}

// Ambiguous are files that show a contract in one program, and a forged one or something else in another.
// They do that before anybody signs them, so all of it is in the signed bytes. length is what the signed
// file will have: programs believe a linearized file only if it knows its own length.
func Ambiguous(length int) map[string][]byte {
	truth, forged := Stream("", Line(72, 700, "Contract")), Stream("", Line(72, 700, "Forged contract"))
	files := ambiguousParts(forged)
	null := map[int]string{draftSpare: "null"}
	add := func(name string, d *draft) { files[name] = d.out }

	// Some programs begin to read a linearized file at the table behind its first object. Here the table at
	// the end does not know it.
	d, _ := linearized(length, forged)
	d.write(draftContent, truth)
	d.finish(d.objects, "")
	add("first_table", d)
	// The same with a table that has an update since.
	d, place := linearized(length, forged)
	d.finish(map[int]int{draftContent: d.write(draftContent, truth)}, fmt.Sprintf("/Prev %d", place))
	add("older_table", d)

	// A second table that only some programs read (ISO 32000-1, 7.5.8.4).
	d = newDraft().contract(null)
	place = d.finish(d.objects, "")
	add("hybrid", d.second(fmt.Sprintf("/Prev %d", place), forged))

	// An object that is there twice, and the table knows only one.
	d = newDraft().contract(null)
	listed := maps.Clone(d.objects)
	d.write(draftContent, forged)
	d.finish(listed, "")
	add("unlisted_object", d)

	// A table that is wrong for one object: some programs then search the file for all of them.
	d = newDraft().contract(null)
	d.objects[draftFont] = d.objects[2]
	d.finish(d.objects, "")
	add("wrong_place", d)

	// An object that is no longer there. A program that skips free entries finds the old one.
	d = newDraft().contract(null)
	place = d.finish(d.objects, "")
	freed := len(d.out)
	d.finish(nil, fmt.Sprintf("/Prev %d", place))
	d.out = append(d.out[:freed], strings.Replace(string(d.out[freed:]), "0 1\n0000000000 65535 f", "4 1\n0000000000 00001 f", 1)...)
	add("freed_object", d)

	for name, other := range map[string]map[int]string{
		// A stream that is longer than it says.
		"wrong_length": {draftSpare: "null", draftContent: strings.Replace(truth, "\nendstream", Line(72, 600, "Forged part")+"\nendstream", 1)},
		// A page with two contents: one program takes the first, another the last.
		"two_contents": {draftSpare: forged, draftPage: draftedPage("4 0 R /Contents 7 0 R")},
		// A part of the contents that does not exist. Some programs leave out all of them.
		"missing_object": {draftSpare: "null", draftPage: draftedPage(fmt.Sprintf("[4 0 R %d 0 R]", draftMissing))},
		// A part of the contents that lies in another file.
		"other_file": {draftSpare: Stream("/F (https://example.com/forged)", ""), draftPage: draftedPage("[4 0 R 7 0 R]")},
	} {
		d := newDraft().contract(other)
		d.finish(d.objects, "")
		add(name, d)
	}
	return files
}

// second writes one more version of the content, and an update whose second table alone knows it.
func (d *draft) second(trailer, content string) *draft {
	place := d.write(draftContent, content)
	entry := string([]byte{1, byte(place >> 8), byte(place), 0})
	stream := d.write(draftSpare, Stream("/Type /XRef /Size 8 /W [1 2 1] /Index [4 1] /Root 1 0 R", entry))
	d.finish(nil, fmt.Sprintf("/XRefStm %d %s", stream, trailer))
	return d
}

// Sound are files that look like the ones of Ambiguous, but are as programs write them.
func Sound() map[string][]byte {
	truth, early := Stream("", Line(72, 700, "Contract")), Stream("", Line(72, 700, "Draft"))
	files := map[string][]byte{}

	// A linearized file that has an update.
	d, place := linearized(0, early)
	d.out = []byte(strings.Replace(string(d.out), "/L 000000000", fmt.Sprintf("/L %09d", len(d.out)), 1))
	d.finish(map[int]int{draftContent: d.write(draftContent, truth)}, fmt.Sprintf("/Prev %d", place))
	files["linearized"] = d.out

	// More updates.
	d = newDraft().contract(map[int]string{draftSpare: "null", draftContent: early})
	place = d.finish(d.objects, "")
	for _, text := range []string{early, truth} {
		place = d.finish(map[int]int{draftContent: d.write(draftContent, text)}, fmt.Sprintf("/Prev %d", place))
	}
	files["updates"] = d.out

	// Microsoft Office: the second table lists all objects again, and those of the structure in a stream.
	files["office"] = office()

	// PDFium writes the smallest number for a box without borders. Acrobat ends packed data without a last block.
	d = newDraft().contract(map[int]string{
		draftSpare:   "[-2147483648 2147483647 null]",
		draftContent: Stream("/Filter /FlateDecode", flushed(Line(72, 700, "Contract"))),
	})
	d.finish(d.objects, "")
	files["numbers"] = d.out

	// In pictures all programs know photos and samples of two bytes.
	d = newDraft().contract(map[int]string{
		draftMissing: Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /DCTDecode", "photo"),
		draftSpare: Stream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 16"+
			" /Filter /FlateDecode /DecodeParms << /Predictor 15 /BitsPerComponent 16 /Columns 1 >>", deflated("\x00\x7F\xFF", "", 0, "")),
	})
	d.finish(d.objects, "")
	files["pictures"] = d.out

	// Quartz of macOS forgets the end of an object, Cairo writes comments.
	d = newDraft().contract(map[int]string{draftSpare: "null", draftPage: "% 1\n" + draftedPage("4 0 R")})
	d.out = []byte(strings.Replace(string(d.out), "endstream\nendobj", "endstream       ", 1))
	d.finish(d.objects, "")
	files["quirks"] = d.out
	return files
}

// office writes the page like Microsoft Word: the structure lies in a stream, which only the second table
// lists. The first one says that these objects are free.
func office() []byte {
	const structure, stream, second, size = 6, 7, 8, 9
	d := newDraft().contract(map[int]string{1: "<< /Type /Catalog /Pages 2 0 R /StructTreeRoot << /Type /StructTreeRoot /K 6 0 R >> >>"})
	first := maps.Clone(d.objects)
	d.write(stream, objectStream([]packedObject{{structure, "<< /Type /StructElem /S /Document /Pg 5 0 R >>"}}))
	first[second], d.objects[second] = len(d.out), len(d.out)

	var free, all []byte
	for number := range size {
		place, listed := first[number]
		entry := fmt.Sprintf("%010d 00000 n \n", place)
		if !listed {
			entry = fmt.Sprintf("%010d 65535 f \n", 0)
		}
		free = append(free, entry...)
		row := []byte{1, byte(d.objects[number] >> 8), byte(d.objects[number]), 0}
		switch number {
		case 0:
			row = make([]byte, 4)
		case structure:
			row = []byte{2, 0, stream, 0}
		}
		all = append(all, row...)
	}
	d.write(second, Stream(fmt.Sprintf("/Type /XRef /Size %d /W [1 2 1] /Root 1 0 R", size), string(all)))
	place := len(d.out)
	trailer := fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R", size)
	d.out = fmt.Appendf(d.out, "xref\n0 %d\n%s%s >>\nstartxref\n%d\n%%%%EOF\n", size, free, trailer, place)
	return fmt.Appendf(d.out, "xref\n0 0\n%s /Prev %d /XRefStm %d >>\nstartxref\n%d\n%%%%EOF\n", trailer, place, d.objects[second], len(d.out))
}
