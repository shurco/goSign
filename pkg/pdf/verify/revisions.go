package verify

import (
	"slices"
	"strings"

	"github.com/digitorus/pdf"

	"github.com/shurco/gosign/pkg/pdf/engine"
)

// comparison walks a file as it was signed and as it is now, both from the catalog. Allowed are only a
// new signature with its field on a page, a document time stamp, the data for a later check in /DSS, and
// the description of the file in /Metadata.
type comparison struct {
	data         []byte
	end          int // of the signed bytes
	signed, now  *pdf.Reader
	noSignatures bool                // the certification allows no other signature
	written      map[uint32]bool     // the objects of the updates
	fields       map[pdf.Ptr]pdf.Ptr // that got a signature, with this signature
	seen         map[[2]pdf.Ptr]bool
	waiting      [][2]pdf.Value
}

// unchanged tells whether the file after the signed bytes still says what was signed, and which
// signatures drew on its pages after that.
func (s *source) unchanged(end int, now *pdf.Reader, e *engine.Engine) ([]drawnField, error) {
	if end == len(s.data) {
		return nil, nil
	}
	written, err := s.checkUpdates(end)
	if err != nil {
		return nil, err
	}
	signed, err := s.open(end)
	if err != nil {
		return nil, errDoubt
	}
	c := comparison{
		data: s.data, end: end, signed: signed, now: now, written: written,
		noSignatures: certifiedFinal(signed), fields: map[pdf.Ptr]pdf.Ptr{}, seen: map[[2]pdf.Ptr]bool{},
	}
	if err := c.run(); err != nil {
		return nil, err
	}
	before, err := c.drawn(signed)
	if err != nil {
		return nil, err
	}
	after, err := c.drawn(now)
	if err != nil {
		return nil, err
	}
	return after, s.looksSame(e, end, before, after)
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
		return c.grown(old, now, "Annots", func(widget pdf.Value) bool {
			_, added := c.fields[widget.GetPtr()]
			return added
		})
	case old.Kind() == pdf.Dict && old.Key("FT").Name() == "Sig" && old.Key("V").IsNull() && !leadsNowhere(old, "V") && c.isNewSignature(now):
		c.fields[now.GetPtr()] = now.Key("V").GetPtr()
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
	if leadsNowhere(old, "AcroForm") || leadsNowhere(now, "AcroForm") {
		return errDoubt
	}
	if oldForm.IsNull() && form.IsNull() {
		return nil
	}
	if err := c.dictionary(oldForm, form, 0, "Fields", "SigFlags"); err != nil {
		return err
	}
	return c.grown(oldForm, form, "Fields", func(field pdf.Value) bool {
		for _, key := range field.Keys() {
			if !slices.Contains(newFieldKeys, key) {
				return false
			}
		}
		// In the signed bytes it would be something that a signer did not see, and that nothing has read
		// as strictly as the updates.
		if field.Key("FT").Name() != "Sig" || !c.written[field.GetPtr().GetID()] || !c.isNewSignature(field) {
			return false
		}
		c.fields[field.GetPtr()] = field.Key("V").GetPtr()
		return true
	})
}

// isLost tells whether a value is what the library gives for a reference to an object that it does not
// find. Another program can find one, or the next update can bring it. The value null has a place.
func isLost(v pdf.Value) bool { return v.IsNull() && v.GetPtr() == pdf.Ptr{} }

func leadsNowhere(dictionary pdf.Value, key string) bool {
	return slices.Contains(dictionary.Keys(), key) && isLost(dictionary.Key(key))
}

// grown compares an array of objects in two dictionaries. In the new one there may be more objects, if they are allowed.
func (c *comparison) grown(oldParent, nowParent pdf.Value, key string, allowed func(pdf.Value) bool) error {
	if leadsNowhere(oldParent, key) || leadsNowhere(nowParent, key) {
		return errDoubt
	}
	old, now := oldParent.Key(key), nowParent.Key(key)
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
	if old.Err() != nil || now.Err() != nil || isLost(old) || isLost(now) || len(c.seen) > maxObjects {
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
