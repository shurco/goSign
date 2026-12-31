package verify

import (
	"slices"

	"github.com/digitorus/pdf"
)

// pageTree collects the pages of a file.
type pageTree struct {
	pages []pdf.Value
	seen  map[pdf.Ptr]bool
}

// pages are the pages in the tree of the catalog, in the order of the file. Every other tree than one after
// the book is a doubt: some programs take a page with children for a page, others for a part of the tree.
// Some take what a page inherits from the way that led to it, others from its /Parent.
func pages(reader *pdf.Reader) ([]pdf.Value, error) {
	catalog := reader.Trailer().Key("Root")
	root := catalog.Key("Pages")
	if root.GetPtr() == catalog.GetPtr() || root.Key("Kids").IsNull() || !root.Key("Parent").IsNull() {
		return nil, errDoubt
	}
	t := pageTree{seen: map[pdf.Ptr]bool{}}
	if _, err := t.add(root, 0); err != nil {
		return nil, err
	}
	return t.pages, nil
}

// add reads a part of the tree and returns the number of its pages.
func (t *pageTree) add(node pdf.Value, depth int) (int, error) {
	if node.Kind() != pdf.Dict || t.seen[node.GetPtr()] || len(t.seen) > maxObjects || depth > maxDepth {
		return 0, errDoubt
	}
	t.seen[node.GetPtr()] = true
	kids, kind := node.Key("Kids"), node.Key("Type").Name()
	// With null some programs take the value of the node above, others their own default.
	for _, key := range []string{"MediaBox", "CropBox", "Rotate", "Resources"} {
		if node.Key(key).IsNull() && slices.Contains(node.Keys(), key) {
			return 0, errDoubt
		}
	}
	if kind == "Page" && !slices.Contains(node.Keys(), "Kids") {
		t.pages = append(t.pages, node)
		return 1, checkContents(node.Key("Contents"))
	}
	if kind != "Pages" || kids.Kind() != pdf.Array {
		return 0, errDoubt
	}
	count := 0
	for i := range kids.Len() {
		kid := kids.Index(i)
		if kid.Key("Parent").GetPtr() != node.GetPtr() {
			return 0, errDoubt
		}
		found, err := t.add(kid, depth+1)
		if err != nil {
			return 0, err
		}
		count += found
	}
	if node.Key("Count").Int64() != int64(count) {
		return 0, errDoubt
	}
	return count, nil
}

// checkContents wants streams and nothing else: at another part Poppler leaves the whole page empty. A stream that
// calls itself a picture would get around the rules for text in checkContent.
func checkContents(contents pdf.Value) error {
	parts := []pdf.Value{contents}
	if contents.Kind() == pdf.Array {
		parts = make([]pdf.Value, contents.Len())
		for i := range parts {
			parts[i] = contents.Index(i)
		}
	}
	for _, part := range parts {
		if part.Kind() != pdf.Stream && !contents.IsNull() || part.Key("Subtype").Name() == "Image" {
			return errDoubt
		}
	}
	return nil
}
