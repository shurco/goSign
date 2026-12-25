package mail

import (
	"bytes"
	"cmp"
	"fmt"
	"html"
	"strings"
	"text/template/parse"
)

// The limits of a text that html/template reads. They are far above what an email needs.
const (
	maxBrackets = 20_000   // of "<"
	maxEscapes  = 1_000    // of "\" and "`"
	maxRun      = 32 << 10 // bytes without a "<"
)

// limitWork refuses a text that html/template would read for a long time, and prepares the tree
// of the others. The engine reads the rest of a text node again for every "<" that starts no tag,
// for every quote and every attribute in <style>, <title> and <script>. In CSS it reads a string
// again for every "\", and it copies the list of the open "`${" for every {{if}}. So a node gets
// one "<" at most and a limited size, and the number of the other characters is limited. These
// count also as entities like "&#92;", which the engine decodes in an attribute. A "<" does not:
// only a real one starts a tag or makes the engine read the rest again.
func limitWork(source string, tree *parse.Tree) error {
	if strings.Count(source, "<") > maxBrackets {
		return &TemplateError{Reason: fmt.Sprintf(`more than %d "<" are not allowed`, maxBrackets)}
	}
	decoded := html.UnescapeString(source)
	if strings.Count(decoded, `\`)+strings.Count(decoded, "`") > maxEscapes {
		return &TemplateError{Reason: fmt.Sprintf("more than %d \"\\\" and \"`\" are not allowed", maxEscapes)}
	}
	return splitTexts(tree.Root)
}

// splitTexts starts a new text node at every "<". The engine keeps its state from node to node,
// so the email stays the same.
func splitTexts(list *parse.ListNode) error {
	if list == nil { // no {{else}}
		return nil
	}
	var nodes []parse.Node
	for _, node := range list.Nodes {
		switch n := node.(type) {
		case *parse.IfNode:
			if err := cmp.Or(splitTexts(n.List), splitTexts(n.ElseList)); err != nil {
				return err
			}
		case *parse.TextNode:
			for rest := n.Text; len(rest) > 0; {
				end := bytes.IndexByte(rest[1:], '<') + 1
				if end == 0 {
					end = len(rest)
				}
				if end > maxRun {
					return &TemplateError{Reason: fmt.Sprintf("more than %d KB without a tag are not allowed", maxRun>>10)}
				}
				part := *n
				part.Text, rest = rest[:end], rest[end:]
				nodes = append(nodes, &part)
			}
			continue
		}
		nodes = append(nodes, node)
	}
	list.Nodes = nodes
	return nil
}
