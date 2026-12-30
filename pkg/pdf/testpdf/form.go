package testpdf

import (
	"fmt"
	"strings"
)

// Field is a field of a form, or another annotation if Entries names a /Subtype other than /Widget.
type Field struct {
	Entries    string // of its dictionary: /FT, /T, /V, /F and so on
	Appearance string // operators in a box of 200 x 20 points; no appearance if empty
}

// Form is a Letter page with the fields under each other, the first one at 72, 700. AcroForm lists all of them.
func Form(fields ...Field) File {
	f := File{Pages: []Page{{W: 612, H: 792}}}
	var refs strings.Builder
	for i, field := range fields {
		subtype := "/Subtype /Widget"
		if strings.Contains(field.Entries, "/Subtype") {
			subtype = ""
		}
		appearance := ""
		if field.Appearance != "" {
			f.Objects = append(f.Objects, Stream("/Type /XObject /Subtype /Form /BBox [0 0 200 20] /Resources << /Font << /F1 3 0 R >> >>", field.Appearance))
			appearance = fmt.Sprintf("/AP << /N %d 0 R >>", firstObject+len(f.Objects)-1)
		}
		y := 700 - 30*i
		f.Objects = append(f.Objects, fmt.Sprintf("<< /Type /Annot %s /Rect [72 %d 272 %d] %s %s >>", subtype, y, y+20, appearance, field.Entries))
		fmt.Fprintf(&refs, "%d 0 R ", firstObject+len(f.Objects)-1)
	}
	f.Catalog = "/AcroForm << /Fields [" + refs.String() + "] >>"
	f.Pages[0].Extra = "/Annots [" + refs.String() + "]"
	return f
}
