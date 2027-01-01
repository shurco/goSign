package testpdf

import (
	"fmt"
	"strings"
)

// AcroForm is a file of one page with a form of the objects, which are numbered from 4 on, so that one can
// refer to another with /Parent and /Kids. Those with /Subtype /Widget stand on the page, and those without
// /Parent are the fields of the form.
func AcroForm(page Page, objects ...string) File {
	var annots, fields strings.Builder
	for i, object := range objects {
		ref := fmt.Sprintf("%d 0 R ", firstObject+i)
		if strings.Contains(object, "/Subtype /Widget") {
			annots.WriteString(ref)
		}
		if strings.HasPrefix(object, "<<") && !strings.Contains(object, "/Parent") && !strings.Contains(object, "/Type /XObject") {
			fields.WriteString(ref)
		}
	}
	page.Extra += " /Annots [" + annots.String() + "]"
	return File{Pages: []Page{page}, Objects: objects, Catalog: "/AcroForm << /Fields [" + fields.String() + "] >>"}
}

// Widget is the dictionary of a widget at the rectangle: left, bottom, right, top.
func Widget(left, bottom, right, top float64, entries string) string {
	return fmt.Sprintf("<< /Type /Annot /Subtype /Widget /Rect [%g %g %g %g] %s >>", left, bottom, right, top, entries)
}

// ValueAppearance is an appearance with a text. The object is numbered like the others of AcroForm, and a widget names
// it with /AP << /N n 0 R >>: a value that no appearance shows is refused by the import.
func ValueAppearance() string {
	return Stream("/Type /XObject /Subtype /Form /BBox [0 0 200 20] /Resources << /Font << /F1 3 0 R >> >>", "BT /F1 12 Tf 2 5 Td (value) Tj ET")
}

// Choices is a form with a group of three radio buttons, a drop-down and a list box of several choices.
func Choices() File {
	radio := func(x float64, state string) string {
		return Widget(x, 600, x+12, 612, "/Parent 4 0 R /AS /Off /AP << /N << /"+state+" 9 0 R /Off 9 0 R >> >>")
	}
	return AcroForm(Page{W: 612, H: 792},
		"<< /FT /Btn /T (size) /Ff 49152 /Kids [5 0 R 6 0 R 7 0 R] >>", // radio, no toggle to off
		radio(72, "small"), radio(100, "medium"), radio(128, "large"),
		Widget(72, 560, 272, 580, "/FT /Ch /T (city) /Ff 131072 /Opt [(Bonn) (Kiel)] /V (Kiel) /AP << /N 11 0 R >>"),
		Stream("/Type /XObject /Subtype /Form /BBox [0 0 12 12]", ""),
		Widget(72, 500, 272, 540, "/FT /Ch /T (days) /Ff 2097152 /Opt [(Mon) (Tue) (Wed)] /V [(Mon) (Wed)] /I [0 2] /AP << /N 11 0 R >>"),
		ValueAppearance(),
	)
}
