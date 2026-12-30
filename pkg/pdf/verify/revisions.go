package verify

import (
	"slices"
	"strings"

	"github.com/digitorus/pdf"
)

// comparison walks a file as it was signed and as it is now, both from the catalog. Allowed are only a
// new signature with its field on a page, a document time stamp, the data for a later check in /DSS, and
// the description of the file in /Metadata.
type comparison struct {
	data         []byte
	end          int // of the signed bytes
	signed, now  *pdf.Reader
	noSignatures bool             // the certification allows no other signature
	fields       map[pdf.Ptr]bool // the new ones
	seen         map[[2]pdf.Ptr]bool
	waiting      [][2]pdf.Value
}

// unchanged tells whether the file after the signed bytes still says what was signed.
func (s *source) unchanged(end int, now *pdf.Reader) error {
	if end == len(s.data) {
		return nil
	}
	if err := s.checkUpdates(end); err != nil {
		return err
	}
	signed, err := s.open(end)
	if err != nil {
		return errDoubt
	}
	c := comparison{
		data: s.data, end: end, signed: signed, now: now,
		noSignatures: certifiedFinal(signed), fields: map[pdf.Ptr]bool{}, seen: map[[2]pdf.Ptr]bool{},
	}
	return c.run()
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

func (c *comparison) run() error {
	old, now := c.signed.Trailer().Key("Root"), c.now.Trailer().Key("Root")
	c.seen[[2]pdf.Ptr{old.GetPtr(), now.GetPtr()}] = true
	if err := c.catalog(old, now); err != nil {
		return err
	}
	// Objects wait in a list, so that a chain of a thousand bookmarks is not a depth of a thousand.
	for compared := 0; len(c.waiting) > 0; compared++ {
		if compared > maxObjects {
			return errDoubt
		}
		pair := c.waiting[len(c.waiting)-1]
		c.waiting = c.waiting[:len(c.waiting)-1]
		if err := c.object(pair[0], pair[1]); err != nil {
			return err
		}
	}
	return nil
}

func (c *comparison) object(old, now pdf.Value) error {
	switch {
	case old.Kind() == pdf.Dict && old.Key("Type").Name() == "Page":
		if err := c.dictionary(old, now, 0, "Annots"); err != nil {
			return err
		}
		return c.grown(old.Key("Annots"), now.Key("Annots"), func(widget pdf.Value) bool { return c.fields[widget.GetPtr()] })
	case old.Kind() == pdf.Dict && old.Key("FT").Name() == "Sig" && old.Key("V").IsNull() && c.isNewSignature(now):
		return c.dictionary(old, now, 0, "V", "AP", "F", "M") // a field that waited for this signature
	}
	return c.same(old, now, 0)
}

func (c *comparison) catalog(old, now pdf.Value) error {
	if err := c.dictionary(old, now, 0, "AcroForm", "DSS", "Extensions", "Metadata"); err != nil {
		return err
	}
	// Signing programs write the description of the file again with every signature. No page shows it.
	if metadata := now.Key("Metadata"); !metadata.IsNull() && metadata.Key("Type").Name() != "Metadata" {
		return errDoubt
	}
	oldForm, form := old.Key("AcroForm"), now.Key("AcroForm")
	if oldForm.IsNull() && form.IsNull() {
		return nil
	}
	if err := c.dictionary(oldForm, form, 0, "Fields", "SigFlags"); err != nil {
		return err
	}
	return c.grown(oldForm.Key("Fields"), form.Key("Fields"), func(field pdf.Value) bool {
		// More than a signature needs is a doubt: an action, or widgets on other pages.
		for _, key := range field.Keys() {
			if !slices.Contains(newFieldKeys, key) {
				return false
			}
		}
		if field.Key("FT").Name() != "Sig" || !c.isNewSignature(field) {
			return false
		}
		c.fields[field.GetPtr()] = true
		return true
	})
}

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
	box := field.Key("Rect")
	return box.Len() == 4 && box.Index(0).Float64() == box.Index(2).Float64() && box.Index(1).Float64() == box.Index(3).Float64()
}

// grown compares arrays of objects. In the new one there may be more objects, if they are allowed.
func (c *comparison) grown(old, now pdf.Value, allowed func(pdf.Value) bool) error {
	for _, array := range []pdf.Value{old, now} {
		if array.Err() != nil || array.Kind() != pdf.Array && !array.IsNull() {
			return errDoubt
		}
	}
	known := map[pdf.Ptr]bool{now.GetPtr(): true} // the pointer of what lies in the array itself
	for i := range old.Len() {
		known[old.Index(i).GetPtr()] = true
	}
	matched := 0
	for i := range now.Len() {
		item := now.Index(i)
		if known[item.GetPtr()] {
			if matched == old.Len() {
				return errDoubt
			}
			if err := c.child(old, now, old.Index(matched), item, 0); err != nil {
				return err
			}
			matched++
		} else if !allowed(item) {
			return errDoubt
		}
	}
	if matched != old.Len() {
		return errDoubt
	}
	return nil
}

// dictionary compares all entries except some. The old value can be null: then it has none.
func (c *comparison) dictionary(old, now pdf.Value, depth int, except ...string) error {
	keys := func(v pdf.Value) []string {
		return slices.DeleteFunc(v.Keys(), func(key string) bool { return slices.Contains(except, key) })
	}
	if old.Err() != nil || now.Kind() != old.Kind() && !(old.IsNull() && now.Kind() == pdf.Dict) {
		return errDoubt
	}
	all := keys(old)
	if !slices.Equal(all, keys(now)) {
		return errDoubt
	}
	for _, key := range all {
		if err := c.child(old, now, old.Key(key), now.Key(key), depth); err != nil {
			return err
		}
	}
	return nil
}

// child compares two values inside of two others. A value of the library knows only the object where
// it was found: if that is another one, it is an object of its own, which waits for its turn.
func (c *comparison) child(oldParent, nowParent, old, now pdf.Value, depth int) error {
	if old.Err() != nil || now.Err() != nil {
		return errDoubt
	}
	if old.GetPtr() == oldParent.GetPtr() || now.GetPtr() == nowParent.GetPtr() {
		return c.same(old, now, depth+1)
	}
	pair := [2]pdf.Ptr{old.GetPtr(), now.GetPtr()}
	if !c.seen[pair] {
		c.seen[pair] = true
		c.waiting = append(c.waiting, [2]pdf.Value{old, now})
	}
	return nil
}

func (c *comparison) same(old, now pdf.Value, depth int) error {
	if depth > maxDepth || old.Err() != nil || now.Err() != nil {
		return errDoubt
	}
	equal := false
	switch kind := old.Kind(); {
	case isNumber(old) && isNumber(now) && kind != now.Kind():
		equal = old.Float64() == now.Float64()
	case kind != now.Kind():
	case kind == pdf.Null:
		equal = true
	case kind == pdf.Bool:
		equal = old.Bool() == now.Bool()
	case kind == pdf.Integer:
		equal = old.Int64() == now.Int64()
	case kind == pdf.Real:
		equal = old.Float64() == now.Float64()
	case kind == pdf.String:
		equal = old.RawString() == now.RawString()
	case kind == pdf.Name:
		equal = old.Name() == now.Name()
	case kind == pdf.Dict:
		return c.dictionary(old, now, depth)
	case kind == pdf.Stream:
		// Its bytes are in the signed part. A copy of them is a doubt.
		if place(old) != place(now) {
			return errDoubt
		}
		return c.dictionary(old, now, depth)
	case kind == pdf.Array:
		if old.Len() != now.Len() {
			return errDoubt
		}
		for i := range old.Len() {
			if err := c.child(old, now, old.Index(i), now.Index(i), depth); err != nil {
				return err
			}
		}
		return nil
	}
	if !equal {
		return errDoubt
	}
	return nil
}

func isNumber(v pdf.Value) bool { return v.Kind() == pdf.Integer || v.Kind() == pdf.Real }

// place is where the bytes of a stream begin. The library tells it only at the end of its text.
func place(stream pdf.Value) string {
	text := stream.String()
	return text[strings.LastIndexByte(text, '@')+1:]
}
