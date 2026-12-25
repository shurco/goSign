package mail

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/logging"
)

// captureLog returns what the test writes to the log.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var log bytes.Buffer
	logger, previous := zerolog.New(&log), logging.Log
	logging.Log = &logging.Logger{Logger: &logger}
	t.Cleanup(func() { logging.Log = previous })
	return &log
}

func TestMailSend_BrokenOverrideFallsBack(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})
	log := captureLog(t)
	assertLogged := func(step, template string) {
		t.Helper()
		if line := log.String(); strings.Count(line, "\n") != 1 || !strings.Contains(line, `"template":"`+template+`"`) || strings.Contains(line, "Lease") {
			t.Errorf("%s: log = %q, want one line about %s without the values", step, line, template)
		}
		log.Reset()
	}
	vars := Vars{OrgID: p.org, Data: map[string]any{"RecipientName": strings.Repeat("a", 1000), "DocumentName": "Lease"}}
	const builtInSubject = "You have been invited to sign a document"

	for name, content := range map[string]string{
		"syntax": define("{{if}}"), "loop": define("{{range 1000000000}}{{end}}"), "variable": define("{{.Password}}"),
		"no content": "<p>Hello</p>", "size": define(strings.Repeat("{{.RecipientName}}", 1000)),
	} {
		p.replace(t, p.org, "invitation", "en", "Own", content)
		p.send(t, "invitation", "en", vars).assert(t, name, builtInSubject, "Lease", "</html>")
		assertLogged(name, "invitation")
	}

	p.replace(t, p.org, "invitation", "en", "", define("Own text"))
	p.send(t, "invitation", "en", vars).assert(t, "no subject", builtInSubject, "Own text")
	for name, content := range map[string]string{"syntax": "{{", "no place": "Own frame", "size": strings.Repeat("a", maxSize) + `{{template "content" .}}`} {
		p.replace(t, p.org, nameBase, "en", "", content)
		p.send(t, "invitation", "en", vars).assert(t, "frame: "+name, builtInSubject, "Own text", "</html>")
		assertLogged(name, nameBase)
	}

	// A broken text in the language of the organization, for a reader of no known language.
	p.exec(t, `UPDATE organization SET locale = 'de' WHERE id = $1`, p.org)
	p.replace(t, p.org, "invitation", "de", "Kaputt", "{{")
	p.send(t, "invitation", "zh", vars).assert(t, "language of the organization", builtInSubject, `<html lang="en">`)
}

// Check cannot try every mix of the values, so the link is looked for again in the finished email.
func TestMailSend_WithoutLinkFallsBack(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})
	log := captureLog(t)
	const link = "https://подпись.example.com/s/secret?a=1&b=2"
	const sometimes = "Own {{if or .ExpiresAt (not .CustomMessage)}}{{.SigningLink}}{{end}}"
	const hidden = "<style>" + insertContent + "</style>"
	if err := Check("invitation", Template{Content: define(sometimes)}); err != nil {
		t.Fatalf("Check() = %v, so the case is not possible any more", err)
	}

	for step, tt := range map[string]struct{ name, text, frame, message, broken string }{
		"link in the text":      {"invitation", sometimes, "", "", ""},
		"link in a tag":         {"invitation", `Own <a href="{{.SigningLink}}">a</a>`, "", "Hi", ""},
		"link in a bare tag":    {"reminder", `Own <a href={{.SigningLink}}>a</a>`, "", "Hi", ""},
		"no link":               {"invitation", sometimes, "", "Hi", "invitation"},
		"no link in a reminder": {"reminder", sometimes, "", "Hi", "reminder"},
		"not needed":            {"completed", "Own", "", "Hi", ""},
		"hidden by the frame":   {"invitation", "", hidden, "Hi", nameBase},
	} {
		p.exec(t, `DELETE FROM email_template WHERE organization_id = $1`, p.org)
		if tt.text != "" {
			p.replace(t, p.org, tt.name, "en", "", define(tt.text))
		}
		if tt.frame != "" {
			p.replace(t, p.org, nameBase, "en", "", tt.frame)
		}
		log.Reset()
		got := p.send(t, tt.name, "en", Vars{OrgID: p.org, Data: map[string]any{"SigningLink": link, "CustomMessage": tt.message}})
		if own := strings.Contains(got.body, "Own"); own != (tt.broken == "") {
			t.Errorf("%s: own text = %t: %s", step, own, got.body)
		}
		if tt.broken == "" {
			if log.Len() > 0 {
				t.Errorf("%s: log = %s", step, log.String())
			}
			continue
		}
		got.assert(t, step, BuiltIn(tt.name, "en").Subject, `<a href="https://%d0%bf`, `class="button"`)
		if line := log.String(); !strings.Contains(line, "{{.SigningLink}} is missing") || !strings.Contains(line, `"template":"`+tt.broken+`"`) || strings.Contains(line, "secret") {
			t.Errorf("%s: log = %q, want the reason for %s without the link", step, line, tt.broken)
		}
	}
}
