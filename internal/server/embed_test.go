package server

import (
	"net/http"
	"strings"
	"testing"
)

const embedSettings = "/v1/settings/embed"

// embedPapers gives two organizations, each with the token of a sent document.
func embedPapers(t *testing.T) (ours, theirs office, one, two string) {
	t.Helper()
	useDataDir(t)
	app := newAccessApp(t)
	ours, theirs = newOffice(t, app, "ann"), newOffice(t, app, "ann")
	token := func(o office) string {
		t.Helper()
		return o.token(t, o.owner, o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "")), 0)
	}
	return ours, theirs, token(ours), token(theirs)
}

func (o office) allow(t *testing.T, origins string) {
	t.Helper()
	o.assert(t, o.owner, http.MethodPut, embedSettings, `{"origins":`+origins+`}`, http.StatusOK, "")
}

// framed checks the sites that may show the page at path in a frame.
func (a accessApp) framed(t *testing.T, path, sources string) {
	t.Helper()

	xFrame := ""
	if sources == "'none'" {
		xFrame = "SAMEORIGIN"
	}
	got := a.send(t, auth{}, http.MethodGet, path, "")
	csp := got.header.Get("Content-Security-Policy")
	if got.status != http.StatusOK || csp != "frame-ancestors "+sources || got.header.Get("X-Frame-Options") != xFrame {
		t.Errorf("%s: %d, %q and X-Frame-Options %q, want frame-ancestors %s", path, got.status, csp, got.header.Get("X-Frame-Options"), sources)
	}
}

func TestEmbed_FrameAncestorsPerOrg(t *testing.T) {
	ours, theirs, one, two := embedPapers(t)
	both := func(token, sources string) {
		t.Helper()
		for _, page := range []string{"/embed/", "/s/"} {
			ours.framed(t, page+token, sources)
			ours.framed(t, page+token+"/", sources)
		}
	}

	both(one, "'none'")
	ours.allow(t, `["https://app.example.com","https://*.example.org"]`)
	both(one, "https://app.example.com https://*.example.org")
	both(two, "'none'")
	theirs.allow(t, `["http://localhost:5173"]`)
	both(one, "https://app.example.com https://*.example.org")
	both(two, "http://localhost:5173")
	ours.allow(t, `[]`)
	both(one, "'none'")
}

// A token that opens nothing gets the answer of an organization without a list.
func TestEmbed_InvalidTokenNone(t *testing.T) {
	ours, _, one, _ := embedPapers(t)
	ours.allow(t, `["https://app.example.com"]`)

	for _, path := range []string{
		"/embed/x", "/s/x", "/embed/" + one + "A", "/embed/", "/embed/" + one + "/config", "/s/" + one + "/x",
		"/EMBED/" + one, "/templates/" + one, "/embed/%22%3E", "/",
	} {
		ours.framed(t, path, "'none'")
	}
}

func TestEmbed_Settings(t *testing.T) {
	ours, theirs, _, _ := embedPapers(t)
	list := func(o office, want string) {
		t.Helper()
		got := o.send(t, o.owner, http.MethodGet, embedSettings, "")
		if got.status != http.StatusOK || string(got.Data) != `{"origins":`+want+`}` {
			t.Errorf("GET: %d %s, want %s", got.status, got.body, want)
		}
	}

	list(ours, `[]`)
	ours.allow(t, `["HTTPS://App.Example.com:443","https://app.example.com","http://localhost:5173"]`)
	list(ours, `["https://app.example.com","http://localhost:5173"]`)
	list(theirs, `[]`)

	got := ours.send(t, ours.owner, http.MethodPut, embedSettings, `{"origins":["https://b.example.com","*"]}`)
	assertAnswer(t, "a bad address", got, http.StatusBadRequest, "validation_failed")
	if string(got.Data) != `{"origin":"*"}` {
		t.Errorf("data = %s, want the refused address", got.Data)
	}
	for _, body := range []string{`{}`, `{"origins":null}`, `{"origins":"https://a.example"}`} {
		ours.assert(t, ours.owner, http.MethodPut, embedSettings, body, http.StatusBadRequest, "validation_failed")
	}
	many := `{"origins":["https://a.example"` + strings.Repeat(`,"https://a.example"`, 20) + `]}`
	ours.assert(t, ours.owner, http.MethodPut, embedSettings, many, http.StatusBadRequest, "validation_failed")
	list(ours, `["https://app.example.com","http://localhost:5173"]`)

	// The other settings of the organization stay.
	var documents string
	read := func() (settings string) {
		t.Helper()
		err := ours.pool.QueryRow(t.Context(), `SELECT (settings->'documents')::text FROM organization WHERE id = $1`, ours.org).Scan(&settings)
		if err != nil {
			t.Fatal(err)
		}
		return settings
	}
	ours.exec(t, `UPDATE organization SET settings = jsonb_set(coalesce(settings, '{}'), '{documents}', '{"expiry_days":7}') WHERE id = $1`, ours.org)
	documents = read()
	ours.allow(t, `["https://c.example.com"]`)
	if got := read(); got != documents {
		t.Errorf("documents settings = %s, want %s", got, documents)
	}
}
