package engine_test

import (
	"bytes"
	"compress/flate"
	"crypto/md5"
	"crypto/rc4"
	"fmt"
	"strings"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// endless is a page that is filled 100,000 times with a gradient. It needs many minutes and little memory.
func endless() []byte {
	page := letter(strings.Repeat("/S sh ", 100_000))
	page.Extra = `/Resources << /Shading << /S << /ShadingType 2 /ColorSpace /DeviceRGB /Coords [0 0 612 792]
		/Function << /FunctionType 2 /Domain [0 1] /C0 [1 0 0] /C1 [0 0 1] /N 1 >> >> >> >>`
	return testpdf.Build(page)
}

// nestedForms is a page with a form that draws the next form ten times, and so on: 10^12 rectangles.
func nestedForms() []byte {
	const levels = 12
	form := "/Type /XObject /Subtype /Form /BBox [0 0 612 792]"
	page := letter("/X Do")
	page.Extra = "/Resources << /XObject << /X 4 0 R >> >>"
	f := testpdf.File{Pages: []testpdf.Page{page}}
	for level := range levels {
		resources := fmt.Sprintf(" /Resources << /XObject << /X %d 0 R >> >>", 5+level)
		f.Objects = append(f.Objects, testpdf.Stream(form+resources, strings.Repeat("/X Do ", 10)))
	}
	f.Objects = append(f.Objects, testpdf.Stream(form, "0 0 100 100 re f"))
	return f.Build()
}

// inflating is a page whose content is about 2 MB in the file and 2 GB in memory.
func inflating(t *testing.T) []byte {
	t.Helper()
	var megabyte bytes.Buffer
	w, err := flate.NewWriter(&megabyte, flate.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(make([]byte, 1<<20)); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil { // ends at a full byte, so the block can be repeated
		t.Fatal(err)
	}
	page := testpdf.Page{W: 612, H: 792, Extra: "/Contents 4 0 R"}
	zlibHeader := "\x78\xda"
	content := testpdf.Stream("/Filter /FlateDecode", zlibHeader+strings.Repeat(megabyte.String(), 2000))
	return testpdf.File{Pages: []testpdf.Page{page}, Objects: []string{content}}.Build()
}

// encrypted is a file that opens with the password. ISO 32000-1, 7.6.3: algorithms 2 and 4, revision 2.
func encrypted(t *testing.T, password string) []byte {
	t.Helper()
	const id = "id"
	padding := "\x28\xBF\x4E\x5E\x4E\x75\x8A\x41\x64\x00\x4E\x56\xFF\xFA\x01\x08\x2E\x2E\x00\xB6\xD0\x68\x3E\x80\x2F\x0C\xA9\xFE\x64\x53\x69\x7A"
	owner := strings.Repeat("o", 32)
	permissions := "\xfc\xff\xff\xff" // -4
	key := md5.Sum([]byte((password + padding)[:32] + owner + permissions + id))
	cipher, err := rc4.NewCipher(key[:5])
	if err != nil {
		t.Fatal(err)
	}
	user := make([]byte, 32)
	cipher.XORKeyStream(user, []byte(padding))
	return testpdf.File{
		Pages: []testpdf.Page{letter("")},
		Trailer: fmt.Sprintf("/ID [<%x> <%x>] /Encrypt << /Filter /Standard /V 1 /R 2 /P -4 /O <%x> /U <%x> >>",
			id, id, owner, user),
	}.Build()
}
