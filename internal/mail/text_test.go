package mail

import (
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

func TestPlainText(t *testing.T) {
	for name, tt := range map[string]struct{ html, want string }{
		"sentences":        {"<h1>Acme</h1>\n<p>Hello\n  <b>Ann</b>,</p><p>bye</p>", "Acme\n\nHello Ann,\n\nbye"},
		"line break":       {"a<br>b<br/>c", "a\nb\nc"},
		"link":             {`<p>Open:</p><p><a class="button" href="https://a.example/s?a=1&amp;b=2" id=x>Sign <b>it</b></a> now</p>`, "Open:\n\nSign it\nhttps://a.example/s?a=1&b=2\nnow"},
		"link shown twice": {`<a href="https://a.example/s">Sign</a><p><small>https://a.example/s</small></p><p>End</p>`, "Sign\nhttps://a.example/s\n\nEnd"},
		"link as text":     {`<a href='https://a.example/s'>https://a.example/s</a>`, "https://a.example/s"},
		"bare link":        {`<A HREF=https://a.example/s>Sign</A>`, "Sign\nhttps://a.example/s"},
		"other links":      {`<a href="mailto:a@example.com">write</a> or <a name="x">read</a>`, "write or read"},
		"hidden":           {"<head><title>T</title><style>p { a > b }</style></head><!-- c --><script>if (a<b) {}</script><p>shown</p>", "shown"},
		"escaped":          {"<p>&lt;b&gt;R&amp;D&#39;s&lt;/b&gt;</p>", "<b>R&D's</b>"},
		"cells":            {"<table><tr><td>a</td><td>b</td></tr><tr><td>c</td></tr></table>", "a b\n\nc"},
		"empty":            {"", ""},
	} {
		if got := plainText(tt.html); got != tt.want {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}
}

// Many mailboxes show or judge the text part, so it says the same as the page and has the link once.
func TestMailSend_TextPart(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})

	const link = "https://app.example.com/a?token=1&x=2"
	const want = "Firmisto\n\nOpen this link to verify your email address:\n\nVerify Email Address\n" + link +
		"\n\nThe link is valid for 24 hours. If you did not create a Firmisto account, ignore this email.\n\nThis email was sent by Firmisto"
	if got := p.send(t, "verify_email", "en", Vars{Data: map[string]any{"Link": link}}).text; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}

	p.replace(t, p.org, "invitation", "en", "", define(`Dear {{.RecipientName}}: <a href="{{.SigningLink}}">here</a>`))
	p.replace(t, p.org, nameBase, "en", "", `{{template "content" .}}<p>Own frame</p>`)
	got := p.send(t, "invitation", "en", Vars{OrgID: p.org, Data: map[string]any{"RecipientName": "Ann & Bob", "SigningLink": "https://app.example.com/s/1"}})
	// The frame of the organization does not have the line of Firmisto: it is added after it
	if want := "Dear Ann & Bob: here\nhttps://app.example.com/s/1\n\nOwn frame\n\nSigned via Firmisto"; got.text != want {
		t.Errorf("own text = %q, want %q", got.text, want)
	}
}
