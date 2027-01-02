package page_test

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

const shownValue = "/Tx BMC BT /F1 12 Tf 2 5 Td (JOHN) Tj ET EMC"

// written is a page with text in a font of its own. more are objects that the font refers to, from 5 on.
func written(font, text string, more ...string) []byte {
	return testpdf.File{
		Objects: append([]string{"<< /Type /Font " + font + " >>"}, more...),
		Pages: []testpdf.Page{{
			W: 612, H: 792,
			Extra:   "/Resources << /Font << /F2 4 0 R >> >>",
			Content: "BT /F2 24 Tf 72 700 Td " + text + " Tj ET",
		}},
	}.Build()
}

func TestInspect_Facts(t *testing.T) {
	liberation, err := os.ReadFile("../../../internal/assets/fonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	form := func(entries, appearance string) []byte {
		return testpdf.Form(testpdf.Field{Entries: entries, Appearance: appearance}).Build()
	}
	const (
		signature = "/V << /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached /ByteRange [0 1 2 3] /Contents <3000> >>"
		cyrillic  = "/Encoding << /BaseEncoding /WinAnsiEncoding /Differences [65 /afii10017 /afii10018 /afii10019] >>"
		latin     = "/Encoding /WinAnsiEncoding"
	)
	inherited := testpdf.File{
		Catalog: "/AcroForm << /Fields [4 0 R] >>",
		Objects: []string{
			"<< /FT /Tx /T (parent) /V (JOHN) /Kids [5 0 R] >>",
			"<< /Type /Annot /Subtype /Widget /Rect [72 700 272 720] /Parent 4 0 R >>",
		},
		Pages: []testpdf.Page{{W: 612, H: 792, Extra: "/Annots [5 0 R]"}},
	}
	outsideOfTheForm := testpdf.Form(testpdf.Field{Entries: "/FT /Tx /T (lonely) /V (JOHN)"})
	outsideOfTheForm.Catalog = ""
	cyrillicField := testpdf.Form(testpdf.Field{Entries: "/FT /Tx /T (name) /V (JOHN)", Appearance: "BT /F9 12 Tf 2 5 Td (ABC) Tj ET"})
	cyrillicField.Objects[0] = testpdf.Stream("/Type /XObject /Subtype /Form /BBox [0 0 200 20] /Resources << /Font << /F9 6 0 R >> >>", "BT /F9 12 Tf 2 5 Td (ABC) Tj ET")
	cyrillicField.Objects = append(cyrillicField.Objects, "<< /Type /Font /Subtype /TrueType /BaseFont /ArialMT "+cyrillic+" >>")

	for name, tc := range map[string]struct {
		data []byte
		want engine.Facts
	}{
		"plain text":     {testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "HELLO")}), engine.Facts{}},
		"divided word":   {testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "we agree-") + testpdf.Line(72, 686, "ment")}), engine.Facts{}},
		"link":           {form("/Subtype /Link /A << /S /URI /URI (https://example.com) >>", ""), engine.Facts{HasLinks: true}},
		"signed":         {form("/FT /Sig /T (sig) "+signature, ""), engine.Facts{Signed: true, HasForm: true}},
		"to be signed":   {form("/FT /Sig /T (sig)", ""), engine.Facts{HasForm: true}},
		"XFA":            {testpdf.File{Catalog: "/AcroForm << /Fields [] /XFA 4 0 R >>", Objects: []string{testpdf.Stream("", "<xdp/>")}, Pages: []testpdf.Page{{W: 612, H: 792}}}.Build(), engine.Facts{XFA: true}},
		"shown value":    {form("/FT /Tx /T (name) /V (JOHN)", shownValue), engine.Facts{HasForm: true}},
		"empty value":    {form("/FT /Tx /T (name) /V ()", ""), engine.Facts{HasForm: true}},
		"no value":       {form("/FT /Tx /T (name)", ""), engine.Facts{HasForm: true}},
		"button":         {form("/FT /Btn /Ff 65536 /T (push)", ""), engine.Facts{HasForm: true}},
		"box not ticked": {form("/FT /Btn /T (box) /V /Off /AS /Off", ""), engine.Facts{HasForm: true}},
		"hidden value":   {form("/FT /Tx /T (name) /V (JOHN) /F 2", ""), engine.Facts{HasForm: true}},

		"value without appearance":           {form("/FT /Tx /T (name) /V (JOHN)", ""), engine.Facts{HasForm: true, LostValue: "name"}},
		"value with a blank appearance":      {form("/FT /Tx /T (name) /V (JOHN)", "/Tx BMC EMC"), engine.Facts{HasForm: true, LostValue: "name"}},
		"value with only a frame":            {form("/FT /Tx /T (name) /V (JOHN)", "0 0 200 20 re S"), engine.Facts{HasForm: true, LostValue: "name"}},
		"choice without appearance":          {form("/FT /Ch /Ff 131072 /Opt [(a) (b)] /T (city) /V (b)", ""), engine.Facts{HasForm: true, LostValue: "city"}},
		"ticked box without appearance":      {form("/FT /Btn /T (box) /V /Yes /AS /Yes", ""), engine.Facts{HasForm: true, LostValue: "box"}},
		"value of the parent":                {inherited.Build(), engine.Facts{HasForm: true, LostValue: "parent"}},
		"field that the form does not list":  {outsideOfTheForm.Build(), engine.Facts{HasForm: true, LostValue: "lonely"}},
		"field without a name":               {form("/FT /Tx /V (JOHN)", ""), engine.Facts{HasForm: true, LostValue: "?"}},
		"Cyrillic in a field, no font":       {cyrillicField.Build(), engine.Facts{HasForm: true, LooseFonts: true}},
		"Cyrillic in ArialMT, no font":       {written("/Subtype /TrueType /BaseFont /ArialMT "+cyrillic, "(ABC)"), engine.Facts{LooseFonts: true}},
		"font with an unknown name, no font": {written("/Subtype /TrueType /BaseFont /Calibri "+latin, "(ABC)"), engine.Facts{LooseFonts: true}},
		"text layer of a scan":               {written("/Subtype /TrueType /BaseFont /Calibri "+latin, "3 Tr (ABC)"), engine.Facts{}},
		"Latin in Helvetica":                 {written("/Subtype /Type1 /BaseFont /Helvetica "+latin, "<41E9FC80979999>"), engine.Facts{}},
		"Latin in ArialMT":                   {written("/Subtype /TrueType /BaseFont /ArialMT "+latin, "(ABC)"), engine.Facts{}},
		"Symbol":                             {written("/Subtype /Type1 /BaseFont /Symbol", "(abc)"), engine.Facts{}},
		"ZapfDingbats":                       {written("/Subtype /Type1 /BaseFont /ZapfDingbats", "(abc)"), engine.Facts{}},
		"Cyrillic in a font of the file": {written("/Subtype /TrueType /BaseFont /ABCDEF+Liberation "+cyrillic+
			" /FontDescriptor << /Type /FontDescriptor /FontName /ABCDEF+Liberation /Flags 32 /FontFile2 5 0 R >>", "(ABC)",
			testpdf.Stream(fmt.Sprintf("/Length1 %d", len(liberation)), string(liberation))), engine.Facts{}},
	} {
		t.Run(name, func(t *testing.T) {
			info, err := page.Inspect(t.Context(), testpdf.Engine(t), tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if info.Facts != tc.want {
				t.Errorf("facts = %+v, want %+v", info.Facts, tc.want)
			}
			if want := []engine.Size{{W: 612, H: 792}}; !slices.Equal(info.Pages, want) {
				t.Errorf("pages = %v, want %v", info.Pages, want)
			}
		})
	}
}

// layered is a page with text on a layer, the object 4. properties is the value of /OCProperties, more are the
// objects from 5 on.
func layered(properties string, more ...string) []byte {
	return testpdf.File{
		Catalog: "/OCProperties " + properties,
		Objects: append([]string{"<< /Type /OCG /Name (Note) >>"}, more...),
		Pages: []testpdf.Page{{
			W: 612, H: 792,
			Extra:   "/Resources << /Font << /F1 3 0 R >> /Properties << /L 4 0 R >> >>",
			Content: "/OC /L BDC " + testpdf.Line(72, 700, "NOTE") + "EMC",
		}},
	}.Build()
}

func TestInspect_HiddenLayers(t *testing.T) {
	const groups = "<< /OCGs [4 0 R] /D "
	member := func(dictionary string, more ...string) []byte {
		return testpdf.File{
			Catalog: "/OCProperties " + groups + "<< >> >>",
			Objects: append([]string{"<< /Type /OCG /Name (Note) >>", dictionary}, more...),
			Pages:   []testpdf.Page{{W: 612, H: 792, Extra: "/Resources << /Properties << /L 5 0 R >> >>"}},
		}.Build()
	}
	for name, tc := range map[string]struct {
		data []byte
		want bool
	}{
		"off":                                    {layered(groups + "<< /OFF [4 0 R] >> >>"), true},
		"off, all by reference":                  {layered("5 0 R", groups+"6 0 R >>", "<< /OFF 7 0 R >>", "[4 0 R]"), true},
		"all off at first":                       {layered(groups + "<< /BaseState /OFF >> >>"), true},
		"shown while a layer is off":             {member("<< /Type /OCMD /OCGs [4 0 R] /P /AllOff >>"), true},
		"shown while a layer is off, references": {member("<< /Type 6 0 R /OCGs [4 0 R] /P 7 0 R >>", "/OCMD", "/AllOff"), true},
		"shown while a layer is on":              {member("<< /Type /OCMD /OCGs [4 0 R] /P /AnyOn >>"), false},
		"on":                                     {layered(groups + "<< /ON [4 0 R] /Order [4 0 R] >> >>"), false},
		"none is off":                            {layered(groups + "<< /OFF [] >> >>"), false},
		"none is off, by reference":              {layered(groups+"<< /OFF 5 0 R >> >>", "[]"), false},
		"all off at first, by reference":         {layered(groups+"<< /BaseState 5 0 R >> >>", "/OFF"), true},
		"off in another configuration":           {layered(groups + "<< >> /Configs [<< /OFF [4 0 R] >>] >>"), false},
		"no layers":                              {letters("ONE"), false},
	} {
		t.Run(name, func(t *testing.T) {
			info, err := page.Inspect(t.Context(), testpdf.Engine(t), tc.data)
			if err != nil || info.HiddenLayers != tc.want {
				t.Errorf("hidden layers = %t, %v, want %t", info.HiddenLayers, err, tc.want)
			}
		})
	}
}

func TestInspect_Refused(t *testing.T) {
	encrypted := testpdf.File{
		Pages:   []testpdf.Page{{W: 612, H: 792}},
		Trailer: "/ID [<00> <00>] /Encrypt << /Filter /Adobe.PubSec /V 1 >>",
	}.Build()
	info, err := page.Inspect(t.Context(), testpdf.Engine(t), encrypted)
	if err != nil || !info.Encrypted || info.Pages != nil {
		t.Errorf("encrypted: %+v, %v, want only Encrypted and no error", info, err)
	}
	if _, err := page.Inspect(t.Context(), testpdf.Engine(t), []byte("no PDF")); !errors.Is(err, engine.ErrDamaged) {
		t.Errorf("no PDF: error = %v, want ErrDamaged", err)
	}
	if _, err := page.Inspect(t.Context(), testpdf.Engine(t), testpdf.Build()); !errors.Is(err, engine.ErrDamaged) {
		t.Errorf("no pages: error = %v, want ErrDamaged", err)
	}
}
