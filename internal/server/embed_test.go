package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestEmbed(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann", "bob")
	send := func() (p paper, ann, bob string) {
		t.Helper()
		p = o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""), linkSigner("bob", ""))
		return p, o.token(t, o.owner, p, 0), o.token(t, o.owner, p, 1)
	}
	check := func(step, token string, wantStatus int) (page, config answer) {
		t.Helper()
		page = o.send(t, auth{}, http.MethodGet, "/embed/"+token, "")
		config = o.send(t, auth{}, http.MethodGet, "/embed/"+token+"/config", "")
		if page.status != wantStatus || config.status != wantStatus {
			t.Errorf("%s: %d %s and %d %s, want %d", step, page.status, page.body, config.status, config.body, wantStatus)
		}
		return page, config
	}

	p, ann, bob := send()
	page, config := check("invited", ann, http.StatusOK)
	if address := testAppURL + "/s/" + ann; page.header.Get("Content-Type") != "text/html" || !strings.Contains(page.body, `<iframe src="`+address+`"`) {
		t.Errorf("page = %s %s, want a frame with %s", page.header.Get("Content-Type"), page.body, address)
	}
	for _, want := range []string{`"slug":"` + ann + `"`, `"embed_url":"/embed/` + ann + `"`, `"direct_url":"` + testAppURL + "/s/" + ann + `"`, `"status":"invited"`} {
		if !strings.Contains(config.body, want) {
			t.Errorf("config = %s, want %s", config.body, want)
		}
	}
	check("waiting, the page explains it", bob, http.StatusOK)

	assertAnswer(t, "ann signs", o.signAnswer(t, ann, "ann", "Ann"), http.StatusOK, "")
	check("signed", ann, http.StatusGone)
	assertAnswer(t, "bob signs", o.signAnswer(t, bob, "bob", "Bob"), http.StatusOK, "")
	check("completed", bob, http.StatusGone)

	_, ann, bob = send()
	o.assertSigner(t, "decline", ann, http.MethodPost, "/decline", "", http.StatusOK, "")
	check("declined", ann, http.StatusGone)
	check("declined by another", bob, http.StatusGone)
	p, ann, _ = send()
	o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+p.ID+"/void", `{"reason":"mistake"}`, http.StatusOK, "")
	check("voided", ann, http.StatusGone)
	p, ann, _ = send()
	o.exec(t, `UPDATE document SET expires_at = now() - interval '1 hour' WHERE id = $1`, p.ID)
	check("expired", ann, http.StatusGone)

	// The page puts the token into HTML and JavaScript.
	for _, token := range []string{"x", ann + "A", "%22%3E%3Cscript%3E"} {
		if page, config := check("unknown", token, http.StatusNotFound); strings.Contains(page.body+config.body, "script") {
			t.Errorf("unknown token: %s, %s", page.body, config.body)
		}
	}
}
