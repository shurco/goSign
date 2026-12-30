package verify

import "github.com/digitorus/pdf"

// newFieldKeys are what a field needs for a new signature. More is a doubt: an action, or widgets on
// other pages.
var newFieldKeys = []string{
	"Type", "Subtype", "FT", "T", "TU", "V", "F", "Ff", "Rect", "P", "AP", "AS", "MK", "BS", "Border", "DA", "Q", "M", "NM", "Lock", "SV",
}

// isNewSignature tells whether a field has a signature that signs the field itself and everything
// before it. An old one would lend its good name to a field that somebody added.
func (c *comparison) isNewSignature(field pdf.Value) bool {
	signature := field.Key("V")
	if !isSignature(signature) {
		return false
	}
	if end, err := covered(c.data, signature); err != nil || end <= c.end {
		return false
	}
	if signature.Key("SubFilter").Name() != timestampFilter {
		return !c.noSignatures
	}
	// A time stamp is not a person: anybody gets one from a trusted service, so it may show nothing.
	return isEmptyBox(field.Key("Rect"))
}

func isEmptyBox(box pdf.Value) bool {
	for i := range box.Len() {
		if !isNumber(box.Index(i)) {
			return false
		}
	}
	return box.Len() == 4 && box.Index(0).Float64() == box.Index(2).Float64() && box.Index(1).Float64() == box.Index(3).Float64()
}

// drawnField is a field on a page that got its signature after the compared one.
type drawnField struct {
	page, index int     // of the entry in /Annots, both from 0
	signature   pdf.Ptr // its value
	empty       bool    // it has no size
}

// drawn finds the fields with a new signature on the pages. A field is on one page: with the same field
// on every page one signature could cover them all.
func (c *comparison) drawn(reader *pdf.Reader) ([]drawnField, error) {
	all, err := pages(reader)
	if err != nil {
		return nil, err
	}
	var found []drawnField
	seen := map[pdf.Ptr]bool{}
	visited := 0
	for page, dictionary := range all {
		annotations := dictionary.Key("Annots")
		if visited += annotations.Len(); visited > maxObjects {
			return nil, errDoubt
		}
		for i := range annotations.Len() {
			field := annotations.Index(i)
			signature, ok := c.fields[field.GetPtr()]
			if !ok {
				continue
			}
			if seen[field.GetPtr()] {
				return nil, errDoubt
			}
			seen[field.GetPtr()] = true
			found = append(found, drawnField{page, i, signature, isEmptyBox(field.Key("Rect"))})
		}
	}
	return found, nil
}

// certifiedFinal tells whether the certification of the file allows no other signature. A level that
// the standard does not know allows nothing either (ISO 32000-1, table 254).
func certifiedFinal(signed *pdf.Reader) bool {
	certification := signed.Trailer().Key("Root").Key("Perms").Key("DocMDP")
	if certification.IsNull() {
		return false
	}
	references := certification.Key("Reference")
	for i := range references.Len() {
		if reference := references.Index(i); reference.Key("TransformMethod").Name() == "DocMDP" {
			level := reference.Key("TransformParams").Key("P")
			return !level.IsNull() && level.Int64() != 2 && level.Int64() != 3
		}
	}
	return true
}
