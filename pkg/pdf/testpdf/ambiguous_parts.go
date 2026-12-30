package testpdf

import (
	"bytes"
	"compress/flate"
	"fmt"
	"strings"
)

// ambiguousParts are files with a table that knows everything. What programs read in different ways is an
// object, a stream or the tree of the pages.
func ambiguousParts(forged string) map[string][]byte {
	const resources = " /Resources << /Font << /F1 3 0 R >> >> >>"
	files := map[string][]byte{"shifted_numbers": shifted()}

	for name, other := range map[string]map[int]string{
		// A program that searches the file finds these, although no table leads to them.
		"hidden_object":  {draftSpare: Stream("", "\nendstream\nendobj\n4 0 obj\n"+forged+"\nendobj")},
		"hidden_trailer": {draftSpare: Stream("", "\ntrailer\n<< /Root 7 0 R >>\n")},
		"hidden_table":   {draftSpare: Stream("/Type /XRef /Size 8 /W [1 1 1] /Index [0 1] /Root 1 0 R", "\x00\x00\x00")},

		// A page with a page in it, a page that names another parent, and a page that is not counted.
		"page_with_kids": {draftSpare: draftedPage("4 0 R"), draftPage: draftedPage("4 0 R /Count 1 /Kids [7 0 R]")},
		"wrong_parent": {
			draftSpare: "<< /Type /Pages /Count 1 /Kids [5 0 R]" + resources,
			draftPage:  strings.Replace(draftedPage("4 0 R"), "/Parent 2", "/Parent 7", 1),
		},
		"wrong_count": {draftSpare: draftedPage("4 0 R"), 2: "<< /Type /Pages /Count 1 /Kids [5 0 R 7 0 R]" + resources},
		// Contents with a part that is not a stream. Some programs then leave the page empty.
		"no_stream": {draftSpare: "null", draftPage: draftedPage("[4 0 R 7 0 R]")},

		// Some programs take the size of the page from the node above, others their own default.
		"null_box": {
			draftSpare: "null", 2: "<< /Type /Pages /Count 1 /MediaBox [0 0 612 792] /Kids [5 0 R]" + resources,
			draftPage: strings.Replace(draftedPage("4 0 R"), "[0 0 612 792]", "null", 1),
		},
		// Text that is packed like a picture: some programs unpack it, others do not. The second one says that it is one.
		"photo_of_text":      {draftSpare: "null", draftContent: Stream("/Filter /DCTDecode", "text")},
		"picture_of_text":    {draftSpare: "null", draftContent: Stream("/Subtype /Image /Filter /DCTDecode", "text")},
		"form_photo_of_text": {draftSpare: Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792] /Filter /DCTDecode", "text")},
		"form_as_picture":    {draftSpare: Stream("/Type /XObject /Subtype /Image /BBox [0 0 612 792] /Filter /DCTDecode", "text")},

		// Two bytes that are spaces in PDFium only: there the page has two contents.
		"space_80": {draftSpare: forged, draftPage: draftedPage("4 0 R /Contents\x80 7 0 R")},
		"space_FF": {draftSpare: forged, draftPage: draftedPage("4 0 R /Contents\xFF 7 0 R")},
		// PDFium forgets what is behind 255 characters, and gives up in the middle of what is nested too deep.
		"long_number": {draftSpare: "null", draftPage: draftedPage(strings.Repeat("0", 255) + "4 0 R")},
		"deep_array":  {draftSpare: strings.Repeat("[", 70) + strings.Repeat("]", 70)},
	} {
		d := newDraft().contract(other)
		d.finish(d.objects, "")
		files[name] = d.out
	}

	for name, content := range ambiguousStreams() {
		d := newDraft().contract(map[int]string{draftSpare: "null", draftContent: content})
		d.finish(d.objects, "")
		files[name] = d.out
	}
	return files
}

// shifted has a table that begins with the number 1 and a free entry. Some programs then count from 0.
func shifted() []byte {
	d := newDraft()
	d.write(2, "<< /Type /Catalog /Pages 3 0 R >>")
	d.write(3, "<< /Type /Pages /Count 1 /Kids [6 0 R] /Resources << /Font << /F1 4 0 R >> >> >>")
	d.write(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	d.write(5, Stream("", Line(72, 700, "Contract")))
	d.write(6, "<< /Type /Page /Parent 3 0 R /MediaBox [0 0 612 792] /Contents 5 0 R >>")
	place := len(d.out)
	d.out = append(d.out, "xref\n1 6\n0000000000 65535 f \n"...)
	for number := 2; number <= 6; number++ {
		d.out = fmt.Appendf(d.out, "%010d 00000 n \n", d.objects[number])
	}
	return fmt.Appendf(d.out, "trailer\n<< /Size 7 /Root 2 0 R >>\nstartxref\n%d\n%%%%EOF\n", place)
}

// ambiguousStreams are contents of a page with a part that only some programs unpack.
func ambiguousStreams() map[string]string {
	truth, forged := Line(72, 700, "Contract"), Line(72, 600, "Forged part")
	const lastBlock = "\x01\x00\x00\xFF\xFF"
	row := fmt.Sprintf("/Columns %d >>", len(forged)-1)
	padded := fmt.Sprintf("%-*s", len(forged)-1, truth)
	return map[string]string{
		// Samples of another size than a byte, which some programs read only in pictures.
		"samples_of_16_bits": Stream("/Filter /FlateDecode /DecodeParms << /Predictor 12 /BitsPerComponent 16 /Columns 50 >>",
			deflated(fmt.Sprintf("\x00%-100s", truth), "", 0, "")),
		"samples_of_4_bits": Stream("/Filter /FlateDecode /DecodeParms << /Predictor 2 /BitsPerComponent 4 /Columns 200 >>",
			deflated(fmt.Sprintf("%-100s", truth), "", 0, "")),
		// The name that /DecodeParms has inside of a page.
		"short_key":      Stream("/Filter /FlateDecode /DP << /Predictor 12 "+row, flushed("\x00"+padded)+lastBlock),
		"unknown_filter": Stream("/Filter /Unknown", truth),
		// Unpacked data that says its length twice, but not the same.
		"damaged_block": Stream("/Filter /FlateDecode", flushed(truth)+"\x01"+string([]byte{byte(len(forged)), 0, 0, 0})+forged),
		"unknown_predictor": Stream("/Filter /FlateDecode /DecodeParms << /Predictor 12 "+row,
			flushed("\x00"+padded+"\x05"+forged[:len(forged)-1])+lastBlock),
		"damaged_digits": Stream("/Filter /ASCIIHexDecode", fmt.Sprintf("%xg%x>", truth, forged)),
	}
}

// flushed packs a text without the last block, so that more can follow.
func flushed(text string) string {
	var out bytes.Buffer
	w, _ := flate.NewWriter(&out, flate.BestCompression)
	_, _ = w.Write([]byte(text))
	_ = w.Flush()
	return "\x78\x9c" + out.String()
}
