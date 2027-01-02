package mail

import (
	"errors"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/brand"
)

func define(content string) string { return `{{define "content"}}` + content + `{{end}}` }

func TestEmailTemplate_InvalidRejected(t *testing.T) {
	frame := func(content string) string { return "<html><body>" + content + "</body></html>" }
	const insert = `{{template "content" .}}`
	valid := map[string]Template{
		nameBase:     {Content: frame(`{{.Branding.CompanyName}}` + insert)},
		"invitation": {Subject: "For {{.RecipientName}}", Content: define(`{{if and .ExpiresAt (not .CustomMessage)}}a{{else if eq .DocumentName "b"}}b{{end}}<a href="{{.SigningLink}}">c</a>{{/* note */}}`)},
		"reminder":   {Content: "\n" + define("no subject {{.SigningLink}}") + "\n"},
		"completed":  {Content: define("no link")},
	}
	for name, text := range valid {
		if err := Check(name, text); err != nil {
			t.Errorf("%s: Check() = %v", name, err)
		}
	}

	for name, tt := range map[string]struct {
		template string
		text     Template
		line     int
		reason   string
	}{
		"syntax":                 {"invitation", Template{Content: define("\n\n{{if .ExpiresAt}}")}, 3, "unexpected EOF"},
		"unknown variable":       {"invitation", Template{Content: define("\n{{.Password}}")}, 2, "{{.Password}} is not a variable"},
		"unknown in a branch":    {"invitation", Template{Content: define("{{if eq .RecipientName \"x\"}}\n{{.Secret}}{{end}}")}, 2, "{{.Secret}} is not a variable"},
		"of another email":       {"invitation", Template{Content: define("{{.Link}}")}, 1, "is not a variable"},
		"all variables":          {"invitation", Template{Content: define("{{.}}")}, 1, "not allowed"},
		"all of the brand":       {"invitation", Template{Content: define("{{.Branding}}")}, 1, "is not a variable"},
		"loop":                   {"invitation", Template{Content: define("{{range 1000000000}}{{end}}")}, 1, "not allowed"},
		"other context":          {"invitation", Template{Content: define("{{with .Branding}}{{end}}")}, 1, "not allowed"},
		"growing text":           {"invitation", Template{Content: define("{{$a := .RecipientName}}\n{{$a = print $a $a}}")}, 1, "not allowed"},
		"function":               {"invitation", Template{Content: define("{{printf \"%1000000d\" 1}}")}, 1, "not allowed"},
		"call of a function":     {"invitation", Template{Content: define("{{call .RecipientName}}")}, 1, "not allowed"},
		"recursion":              {"invitation", Template{Content: define(insert + insert)}, 1, "not allowed"},
		"second template":        {"invitation", Template{Content: define("a") + `{{define "b"}}{{end}}`}, 0, `{{define "content"}}`},
		"no content":             {"invitation", Template{Content: "<p>Hello</p>"}, 0, `{{define "content"}}`},
		"text outside":           {"invitation", Template{Content: "lost" + define("a")}, 0, `{{define "content"}}`},
		"empty":                  {"invitation", Template{}, 0, `{{define "content"}}`},
		"open tag":               {"invitation", Template{Content: define("a\n<a href=\"")}, 2, "ends in a non-text context"},
		"too long":               {"invitation", Template{Content: define(strings.Repeat("a", maxSize))}, 0, "256 KB"},
		"too long a result":      {"invitation", Template{Content: define(strings.Repeat("{{.RecipientName}}", maxSize/20))}, 0, "256 KB"},
		"syntax in a subject":    {"invitation", Template{Subject: "{{if}}", Content: define("a")}, 0, "subject"},
		"unknown in a subject":   {"invitation", Template{Subject: "{{.Password}}", Content: define("a")}, 0, "subject"},
		"long subject":           {"invitation", Template{Subject: strings.Repeat("я", 256), Content: define("a")}, 0, "255"},
		"frame without place":    {nameBase, Template{Content: frame("a")}, 0, insert},
		"frame with two":         {nameBase, Template{Content: frame(insert + insert)}, 0, insert},
		"frame hides content":    {nameBase, Template{Content: frame("<!-- " + insert + " -->")}, 0, insert},
		"frame sometimes":        {nameBase, Template{Content: frame("{{if .ExpiresAt}}" + insert + "{{end}}")}, 0, insert},
		"frame with a condition": {nameBase, Template{Content: frame("{{if or .ExpiresAt (not .CustomMessage)}}" + insert + "{{end}}")}, 0, insert},
		"frame hides in a style": {nameBase, Template{Content: frame("<style>" + insert + "</style>")}, 0, insert},
		"frame hides in a title": {nameBase, Template{Content: frame("{{.DocumentName}}<title>" + insert + "</title>")}, 0, insert},
		"no link":                {"invitation", Template{Content: define("{{.DocumentName}}")}, 0, "{{.SigningLink}} is missing"},
		"no link in a reminder":  {"reminder", Template{Content: define("")}, 0, "{{.SigningLink}} is missing"},
		"link in a comment":      {"invitation", Template{Content: define("a<!-- {{.SigningLink}} -->")}, 0, "{{.SigningLink}} is missing"},
		"link sometimes":         {"invitation", Template{Content: define("{{if .ExpiresAt}}{{.SigningLink}}{{end}}")}, 0, "{{.SigningLink}} is missing"},
		"frame without values":   {nameBase, Template{Content: frame(`{{template "content"}}`)}, 1, "not allowed"},
		"empty frame":            {nameBase, Template{}, 0, insert},
		"frame with a define":    {nameBase, Template{Content: frame(insert) + `{{define "other"}}a{{end}}`}, 0, insert},
		"frame has content":      {nameBase, Template{Content: frame(insert) + define("a")}, 0, insert},
		"frame with a subject":   {nameBase, Template{Subject: "a", Content: frame(insert)}, 0, "subject"},
	} {
		t.Run(name, func(t *testing.T) {
			failure, ok := errors.AsType[*TemplateError](Check(tt.template, tt.text))
			if !ok || failure.Line != tt.line || !strings.Contains(failure.Error(), tt.reason) {
				t.Errorf("Check() = %+v, want line %d and %q", failure, tt.line, tt.reason)
			}
		})
	}
}

func TestBrandValues(t *testing.T) {
	page := func(b brand.Brand, logo *brand.Picture) string {
		t.Helper()
		values := sampleValues("invitation", "")
		values["Branding"] = brandValues(b, logo)
		_, html, err := render(BuiltIn(nameBase, "en").Content, BuiltIn("invitation", "en"), values)
		if err != nil {
			t.Fatal(err)
		}
		return html
	}
	for name, tt := range map[string]struct {
		brand         brand.Brand
		logo          *brand.Picture
		want, without string
	}{
		"no brand":        {want: "<h1>Firmisto</h1>", without: "<img"},
		"name":            {brand: brand.Brand{Name: "Acme"}, want: "<h1>Acme</h1>", without: "Firmisto"},
		"color":           {brand: brand.Brand{Color: "#123456", TextColor: "#ffffff"}, want: "background-color: #123456;", without: "#160a06"},
		"text color":      {brand: brand.Brand{Color: "#ffc93d", TextColor: "#000000"}, want: "color: #000000;", without: "ZgotmplZ"},
		"broken color":    {brand: brand.Brand{Color: "red;} </style>"}, want: "background-color: ", without: "</style>\n;"},
		"wide logo":       {logo: &brand.Picture{Width: 2000, Height: 200}, want: `src="cid:logo@firmisto" width="300"`, without: "<h1>"},
		"high logo":       {logo: &brand.Picture{Width: 400, Height: 400}, want: `width="60"`, without: "<h1>"},
		"footer":          {brand: brand.Brand{Footer: "See you"}, want: "See you", without: "This email was sent by"},
		"footer with tag": {brand: brand.Brand{Footer: "<script>"}, want: "&lt;script&gt;", without: "<script>"},
	} {
		if html := page(tt.brand, tt.logo); !strings.Contains(html, tt.want) || strings.Contains(html, tt.without) {
			t.Errorf("%s: want %q and no %q in %s", name, tt.want, tt.without, html)
		}
	}
}

// A value is text wherever a template puts it.
func TestRender_Escapes(t *testing.T) {
	const evil = `"><script>alert(1)</script>` + "\r\nBcc: other@example.com"
	values := sampleValues("invitation", evil)
	subject, html, err := render(BuiltIn(nameBase, "en").Content, Template{
		Subject: "A & B: {{.DocumentName}}",
		Content: define(`{{.RecipientName}}<a href="{{.SigningLink}}">open</a>`),
	}, values)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<script") {
		t.Errorf("body: %s", html)
	}
	if want := `A & B: "><script>alert(1)</script> Bcc: other@example.com`; subject != want {
		t.Errorf("subject = %q, want %q", subject, want)
	}

	values["SigningLink"] = "javascript:alert(1)"
	if _, html, err = render(BuiltIn(nameBase, "en").Content, BuiltIn("invitation", "en"), values); err != nil || strings.Contains(html, "javascript:") {
		t.Errorf("link: %v, %s", err, html)
	}
}
