package verify

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/digitorus/pdf"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// resources are what /AcroForm/DR of the files of this test names.
type resources struct {
	font, frm uint32
	more      string // further entries of /XObject
}

func (r resources) entry() string {
	return fmt.Sprintf("/DR << /Font << /Helv %d 0 R >> /XObject << /FRM %d 0 R %s >> >>", r.font, r.frm, r.more)
}

// withResources updates the file: /AcroForm gets these resources, and the objects are written.
func withResources(t *testing.T, file []byte, r resources, objects map[uint32]string) []byte {
	t.Helper()

	root := rootOf(t, file)
	list := root.Key("AcroForm").Key("Fields")
	fields := ""
	for i := range list.Len() {
		fields += fmt.Sprintf("%d 0 R ", list.Index(i).GetPtr().GetID())
	}
	objects[root.GetPtr().GetID()] = strings.TrimSuffix(testpdf.Dictionary(root, "AcroForm"), ">>") +
		fmt.Sprintf("/AcroForm << /SigFlags 3 /Fields [%s] %s >> >>", fields, r.entry())
	return testpdf.Update(t, file, objects, "")
}

func nextNumber(t *testing.T, file []byte) uint32 {
	t.Helper()

	reader, err := pdf.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return uint32(reader.Trailer().Key("Size").Int64())
}

func TestVerify_NewFormInResources(t *testing.T) {
	const (
		form = "/Type /XObject /Subtype /Form /BBox [0 0 10 10]"
		font = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"
	)
	a := newAuthority(t)
	base := contract()
	first := nextNumber(t, base)
	old := resources{font: first, frm: first + 1}
	spare := first + 2 // a form that was there when the file was signed
	base = testpdf.Update(t, base, map[uint32]string{
		old.font: font, old.frm: testpdf.Stream(form, ""), spare: testpdf.Stream(form, ""),
	}, "")
	// pdfsign drops /DR, so the signature that has to cover it is made by hand.
	signed := signWith(t, approve(t, base, a.issue("Alice", nil), nil), person(a.issue("Bob", nil)), field{form: old.entry()})
	added := nextNumber(t, signed)
	content := pageOf(t, signed).Key("Contents").GetPtr().GetID()
	drawing := testpdf.Stream(form, "")

	for name, test := range map[string]struct {
		resources resources
		objects   map[uint32]string
		want      Check
	}{
		"the same resources": {old, map[uint32]string{}, CheckPassed},
		"new form":           {resources{font: old.font, frm: added}, map[uint32]string{added: drawing}, CheckPassed},
		"new form and font": {
			resources{font: added + 1, frm: added}, map[uint32]string{added: drawing, added + 1: strings.Replace(font, "Helvetica", "Courier", 1)}, CheckFailed,
		},
		"new form and another name": {
			resources{font: old.font, frm: added, more: fmt.Sprintf("/Other %d 0 R", added)}, map[uint32]string{added: drawing}, CheckFailed,
		},
		"page content":            {resources{font: old.font, frm: content}, map[uint32]string{}, CheckFailed},
		"form of the signed part": {resources{font: old.font, frm: spare}, map[uint32]string{}, CheckFailed},
		"new stream that is no form": {
			resources{font: old.font, frm: added}, map[uint32]string{added: testpdf.Stream("/Type /XObject /Subtype /Image", "")}, CheckFailed,
		},
		"new dictionary that is no stream": {
			resources{font: old.font, frm: added}, map[uint32]string{added: "<< " + form + " >>"}, CheckFailed,
		},
	} {
		t.Run(name, func(t *testing.T) {
			report := mustCheck(t, withResources(t, signed, test.resources, test.objects), a.options(t))
			i := slices.IndexFunc(report.Signatures, func(s Signature) bool { return s.Signer == "Bob" })
			if i < 0 || report.Signatures[i].Coverage != test.want {
				t.Fatalf("report: %+v, want coverage %s", report, test.want)
			}
		})
	}
}
