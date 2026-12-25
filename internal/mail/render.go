package mail

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"html/template"
	"regexp"
	"slices"
	"strconv"
	"strings"
	texttemplate "text/template"
	"text/template/parse"
	"unicode"
	"unicode/utf8"
)

const (
	maxSize          = 256 << 10 // of a template and of a finished email, in bytes
	maxRead          = 1 << 20   // of the values that a template reads, in bytes
	maxSubjectLength = 255       // of a template, as in the database

	insertContent = `{{template "content" .}}`
)

var errTooLarge = errors.New("the email is larger than 256 KB")

// The variables of the emails. All are texts and are empty if the sender has no value.
var (
	documentVariables = []string{"RecipientName", "DocumentName", "SigningLink", "ExpiresAt", "SenderName", "CustomMessage"}
	signInVariables   = []string{"DocumentName", "Link", "OrganizationName", "NewEmail"} // the frame needs the first one
	brandVariables    = []string{"CompanyName", "PrimaryColor", "LogoURL", "CustomCSS", "EmailFooterText", "TermsURL", "PrivacyURL"}
)

func variables(name string) []string {
	if Editable(name) {
		return documentVariables
	}
	return signInVariables
}

// TemplateError tells what is wrong in a template that a person has written.
type TemplateError struct {
	Line   int // 0 if the fault has no place
	Reason string
}

func (e *TemplateError) Error() string {
	if e.Line == 0 {
		return e.Reason
	}
	return fmt.Sprintf("line %d: %s", e.Line, e.Reason)
}

// Check tells why an organization cannot use the text for the email. Every error is a *TemplateError.
func Check(name string, text Template) error {
	switch {
	case len(text.Content) > maxSize:
		return &TemplateError{Reason: errTooLarge.Error()}
	case utf8.RuneCountInString(text.Subject) > maxSubjectLength:
		return &TemplateError{Reason: fmt.Sprintf("the subject is longer than %d characters", maxSubjectLength)}
	case name == nameBase && text.Subject != "":
		return &TemplateError{Reason: "the frame of the emails has no subject"}
	}

	const sampleText, sampleLink = "https://example.com/sample", "https://example.com/sign"
	frame, content := insertContent, text // alone, so that a tag that stays open is seen
	needed, reason := "", ""
	switch name {
	case nameBase:
		frame, content = text.Content, BuiltIn("invitation", "en")
		needed, reason = `<a href="`+sampleLink+`"`, "the frame must always show the text of the email: "+insertContent
	case "invitation", "reminder":
		needed, reason = sampleLink, "{{.SigningLink}} is missing, without it nobody can open the document"
	}
	for _, value := range []string{sampleText, ""} { // both ways of every {{if}}
		values := sampleValues(name, value)
		if needed != "" {
			values["SigningLink"] = sampleLink // these emails always have one
		}
		_, html, err := render(frame, content, values)
		if err != nil {
			return templateError(err, text.Content)
		}
		if !strings.Contains(html, needed) {
			return &TemplateError{Reason: reason}
		}
	}
	return nil
}

func sampleValues(name, value string) map[string]any {
	values, brand := map[string]any{}, map[string]any{}
	for _, variable := range variables(name) {
		values[variable] = value
	}
	for _, variable := range brandVariables {
		brand[variable] = value
	}
	values["Branding"] = brand
	return values
}

// enginePrefix is how the packages text/template and html/template start an error.
var enginePrefix = regexp.MustCompile(`^(?:html/)?template: ?(?:\w+:(?:(\d+):)?(?:\d+:)?)? ?`)

// templateError makes an error of the template engine readable for the author of the content.
func templateError(err error, content string) *TemplateError {
	if known, ok := errors.AsType[*TemplateError](err); ok {
		return known
	}
	if errors.Is(err, errTooLarge) {
		return &TemplateError{Reason: errTooLarge.Error()}
	}
	failure := &TemplateError{Reason: err.Error()}
	if place := enginePrefix.FindStringSubmatch(failure.Reason); place != nil {
		failure.Line, _ = strconv.Atoi(place[1])
		failure.Reason = failure.Reason[len(place[0]):]
	}
	if escaping, ok := errors.AsType[*template.Error](err); ok && escaping.ErrorCode == template.ErrEndContext {
		failure.Line = strings.Count(content, "\n") + 1 // the engine gives no line for what is open at the end
	}
	return failure
}

// render puts the content into the frame and fills both, and the subject, with the values.
func render(frame string, text Template, values map[string]any) (subject, html string, err error) {
	page, err := parsePage(frame, text.Content, values)
	if err != nil {
		return "", "", err
	}
	var body limitedBuffer
	if err := page.Execute(&body, values); err != nil {
		return "", "", err
	}
	if subject, err = renderSubject(text.Subject, values); err != nil {
		return "", "", &TemplateError{Reason: "the subject: " + templateError(err, "").Reason}
	}
	return subject, body.String(), nil
}

func parsePage(frame, content string, values map[string]any) (*template.Template, error) {
	page, err := template.New("frame").Parse(frame)
	if err != nil {
		return nil, err
	}
	places := 0
	if err := checkTree(page.Tree, values, func(n *parse.TemplateNode) bool {
		places++
		return n.String() == insertContent
	}); err != nil {
		return nil, err
	}
	alwaysShown := slices.ContainsFunc(page.Tree.Root.Nodes, func(n parse.Node) bool { return n.String() == insertContent })
	if places != 1 || !alwaysShown || len(page.Templates()) != 1 {
		return nil, &TemplateError{Reason: "the frame needs " + insertContent + " exactly once, outside of every {{if}}, and no {{define}}"}
	}
	if err := limitWork(frame, page.Tree); err != nil {
		return nil, err
	}

	text, err := template.New("text").Parse(content)
	if err != nil {
		return nil, err
	}
	inner := text.Lookup("content")
	if inner == nil || len(text.Templates()) != 2 || !parse.IsEmptyTree(text.Tree.Root) {
		return nil, &TemplateError{Reason: `the whole text must be between {{define "content"}} and {{end}}`}
	}
	if err := cmp.Or(checkTree(inner.Tree, values, nil), limitWork(content, inner.Tree)); err != nil {
		return nil, err
	}
	_, err = page.AddParseTree("content", inner.Tree)
	return page, err
}

// renderSubject fills the subject as plain text on one line.
func renderSubject(subject string, values map[string]any) (string, error) {
	line, err := texttemplate.New("subject").Parse(subject)
	if err != nil {
		return "", err
	}
	if len(line.Templates()) > 1 {
		return "", errors.New("{{define}} is not allowed")
	}
	if err := checkTree(line.Tree, values, nil); err != nil {
		return "", err
	}
	var text limitedBuffer
	if err := line.Execute(&text, values); err != nil {
		return "", err
	}
	return strings.Join(strings.FieldsFunc(text.String(), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " "), nil
}

// functions are the ones that cannot make a text longer or call anything.
var functions = []string{"and", "or", "not", "eq", "ne"}

// lookup returns the text for a name like DocumentName or Branding.LogoURL, nil if there is none.
func lookup(values map[string]any, name []string) any {
	brand, _ := values["Branding"].(map[string]any)
	if len(name) == 2 && name[0] == "Branding" {
		return brand[name[1]]
	}
	if len(name) == 1 && name[0] != "Branding" {
		return values[name[0]]
	}
	return nil
}

// checkTree refuses everything but text, the variables and conditions. A template comes from a
// user: without loops, calls of other templates and own variables, every part of it runs once at
// most. The values that it reads have a limit too, because a place like the name of an attribute
// drops a long value after reading it. What html/template does before that is up to limitWork.
// mayInsert decides about {{template}}; nil refuses it.
func checkTree(tree *parse.Tree, values map[string]any, mayInsert func(*parse.TemplateNode) bool) error {
	refuse := func(node parse.Node, reason string) error {
		place, _ := tree.ErrorContext(node) // "name:line:column"
		line, _ := strconv.Atoi(strings.Split(place, ":")[1])
		return &TemplateError{Line: line, Reason: reason}
	}

	read := 0 // bytes of values
	var check func(node parse.Node) error
	checkAll := func(nodes ...parse.Node) error {
		for _, node := range nodes {
			if err := check(node); err != nil {
				return err
			}
		}
		return nil
	}
	check = func(node parse.Node) error {
		switch n := node.(type) {
		case *parse.TextNode, *parse.StringNode:
			return nil
		case *parse.ListNode:
			if n == nil { // no {{else}}
				return nil
			}
			return checkAll(n.Nodes...)
		case *parse.ActionNode:
			return check(n.Pipe)
		case *parse.IfNode:
			return checkAll(n.Pipe, n.List, n.ElseList)
		case *parse.PipeNode:
			if len(n.Decl) > 0 {
				return refuse(n, "own variables are not allowed")
			}
			for _, command := range n.Cmds {
				if err := checkAll(command.Args...); err != nil {
					return err
				}
			}
			return nil
		case *parse.IdentifierNode:
			if slices.Contains(functions, n.Ident) {
				return nil
			}
			return refuse(n, "the function "+n.Ident+" is not allowed, only "+strings.Join(functions, ", "))
		case *parse.FieldNode:
			value := lookup(values, n.Ident)
			if value == nil {
				return refuse(n, "{{"+n.String()+"}} is not a variable of this email")
			}
			if read += len(fmt.Sprint(value)); read > maxRead {
				return errTooLarge
			}
			return nil
		case *parse.TemplateNode:
			if mayInsert != nil && mayInsert(n) {
				return nil
			}
		}
		return refuse(node, cut(node.String(), 60)+" is not allowed")
	}
	return check(tree.Root)
}

// limitedBuffer refuses what makes an email too large, while the template still runs.
type limitedBuffer struct{ text bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.text.Len()+len(p) > maxSize {
		return 0, errTooLarge
	}
	return b.text.Write(p)
}

func (b *limitedBuffer) String() string { return b.text.String() }
