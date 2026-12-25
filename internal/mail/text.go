package mail

import (
	"html"
	"regexp"
	"strings"
)

var (
	hiddenPart = regexp.MustCompile(`(?is)<(?:title|style|script)\b.*?</(?:title|style|script)\s*>|<!--.*?-->`)
	webLink    = regexp.MustCompile(`(?is)<a\s(?:[^>]*\s)?href\s*=\s*(?:"(https?:[^"]*)"|'(https?:[^']*)'|(https?:[^\s>]*))[^>]*>(.*?)</a\s*>`)
	paragraph  = regexp.MustCompile(`(?i)</?(?:p|div|h[1-6]|table|tr|ul|ol|li|hr|blockquote)\b[^>]*>`)
	lineBreak  = regexp.MustCompile(`(?i)<br\b[^>]*>`)
	cell       = regexp.MustCompile(`(?i)</t[dh]\s*>`)
	anyTag     = regexp.MustCompile(`</?[a-zA-Z!][^>]*>`)
)

// plainText makes the text part of an email from the finished page: its sentences, and the address
// of every link in a line of its own.
func plainText(page string) string {
	page = hiddenPart.ReplaceAllString(page, "")
	page = strings.Join(strings.Fields(page), " ")
	page = webLink.ReplaceAllString(page, "$4<br>$1$2$3<br>")
	page = cell.ReplaceAllString(page, " ")
	page = lineBreak.ReplaceAllString(page, "\n")
	page = paragraph.ReplaceAllString(page, "\n\n")
	page = html.UnescapeString(anyTag.ReplaceAllString(page, ""))

	var text []string
	last := "" // the last line that is not empty: many emails show the address below the button too
	for line := range strings.SplitSeq(page, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" && len(text) > 0 && text[len(text)-1] != "":
			text = append(text, "")
		case line != "" && line != last:
			text = append(text, line)
			last = line
		}
	}
	return strings.TrimSpace(strings.Join(text, "\n"))
}
