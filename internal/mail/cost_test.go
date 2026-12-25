package mail

import (
	"fmt"
	"html/template"
	"slices"
	"strings"
	"testing"
)

// html/template needs up to half a minute for such a text, so it must not get one: neither when
// the text is saved nor when an email is sent.
func TestEmailTemplate_ExpensiveRejected(t *testing.T) {
	many := func(text string, size int) string { return strings.Repeat(text, size/len(text)) }
	for name, tt := range map[string]struct{ html, reason string }{
		"brackets":                     {many("<", 64<<10), "<"},
		"brackets in a script":         {"<script>" + many("<", 250<<10) + "</script>", "<"},
		"almost ends of a script":      {"<script>" + many("</scrip ", 250<<10) + "</script>", "<"},
		"brackets in a title":          {"<title>" + many("<a", 250<<10) + "</title>", "<"},
		"backslashes in a style":       {`<style>a { b: "` + many(`\\`, 30<<10) + `" }</style>`, `\`},
		"backslashes in an attribute":  {`<p style="a: '` + many(`\\`, 30<<10) + `{{.DocumentName}}'">a</p>`, `\`},
		"backslashes as numbers":       {`<p style="a: '` + strings.Repeat("<"+many("&#92g", 32<<10-10), 7) + `'"></p>`, `\`},
		"backslashes as names":         {`<p style="a: '` + many("&bsol;g", 30<<10) + `{{.DocumentName}}'">a</p>`, `\`},
		"backticks as numbers":         {`<p onclick="` + many("&#x60;${ ", 30<<10) + `">`, "`"},
		"open braces in a script":      {`<p onclick="` + many("`${ ", 30<<10) + `">`, "`"},
		"quotes in a style":            {"<style>" + many(`""`, 200<<10) + "</style>", "32 KB"},
		"attributes of a style":        {"{{if .ExpiresAt}}<style " + many("a ", 200<<10) + "></style>{{end}}", "32 KB"},
		"attributes in the other case": {"{{if .ExpiresAt}}{{else}}<style " + many("a ", 200<<10) + "></style>{{end}}", "32 KB"},
	} {
		t.Run(name, func(t *testing.T) {
			link := `<a href="{{.SigningLink}}">a</a>`
			for step, err := range map[string]error{
				"content": Check("invitation", Template{Content: define(link + tt.html)}),
				"frame":   Check(nameBase, Template{Content: tt.html + insertContent}),
			} {
				if err == nil || !strings.Contains(err.Error(), tt.reason) {
					t.Errorf("%s: Check() = %v, want %q", step, cut(fmt.Sprint(err), 200), tt.reason)
				}
			}
			if _, _, err := render(insertContent, Template{Content: define(tt.html)}, sampleValues("invitation", "")); err == nil {
				t.Error("the text is used to send an email")
			}
		})
	}
}

// A long value in a place where it is dropped, like the name of an attribute, makes no long email.
func TestRender_ManyLongValues(t *testing.T) {
	values := sampleValues("invitation", "")
	values["CustomMessage"] = strings.Repeat("-", 100<<10)
	text := Template{Content: define("<p " + strings.Repeat("{{.CustomMessage}} ", 100) + ">a</p>")}
	if _, _, err := render(insertContent, text, values); err == nil || !strings.Contains(err.Error(), "256 KB") {
		t.Errorf("render() = %v, want a refusal", err)
	}
}

// A rich layout passes, and the limits change nothing in it.
func TestEmailTemplate_RichLayout(t *testing.T) {
	rich := `<!--[if mso]><table width="600"><tr><td><![endif]--><style type="text/css">` +
		strings.Repeat("/* a < b */ .c > td { font: 14px/1.5 \"Segoe UI\", 'Arial'; background: url(https://example.com/a.png); }\n", 150) +
		`@media (max-width: 600px) { .q::before { content: "\201C"; } }</style><table role="presentation">` +
		strings.Repeat(`<tr><td style="padding: 12px 24px; font-family: 'Segoe UI', Arial; color: #333333;" title="1 &lt; 2 < 3">`+
			`{{if .ExpiresAt}}<b>5 < 6 & {{.ExpiresAt}}</b>{{else}}<i>never</i>{{end}}<br/></td></tr>`, 900) +
		`</table><a href="{{.SigningLink}}" style="color: {{.Branding.PrimaryColor}}">Sign {{.DocumentName}}</a>`
	if len(rich) < 150<<10 {
		t.Fatalf("the layout has only %d bytes", len(rich))
	}
	if err := Check("invitation", Template{Content: define(rich)}); err != nil {
		t.Fatalf("content: Check() = %v", err)
	}
	if err := Check(nameBase, Template{Content: "<html><body>" + strings.ReplaceAll(rich, ".SigningLink", ".DocumentName") + insertContent + "</body></html>"}); err != nil {
		t.Fatalf("frame: Check() = %v", err)
	}

	values := sampleValues("invitation", "https://example.com/?a=1&b=<2>")
	var want strings.Builder
	if err := template.Must(template.New("").Parse(rich)).Execute(&want, values); err != nil {
		t.Fatal(err)
	}
	_, got, err := render(insertContent, Template{Content: define(rich)}, values)
	if err != nil {
		t.Fatal(err)
	}
	// Only the number of the spaces that replace a comment in the CSS can differ.
	if !slices.Equal(strings.Fields(got), strings.Fields(want.String())) {
		t.Error("the email differs from what html/template makes of the text")
	}
}
