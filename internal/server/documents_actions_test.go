package server

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// documentRequests are all routes of a document with a signer in the path, and valid bodies.
var documentRequests = []struct{ method, path, body string }{
	{http.MethodGet, "", ""},
	{http.MethodPatch, "", `{"title":"New"}`},
	{http.MethodPatch, "", `{"external_id":"x","metadata":{"a":1}}`},
	{http.MethodPost, "/send", ""},
	{http.MethodPost, "/void", `{"reason":"no"}`},
	{http.MethodPost, "/remind", ""},
	{http.MethodPost, "/seal", ""},
	{http.MethodGet, "/file", ""},
	{http.MethodGet, "/events", ""},
	{http.MethodGet, "/signers", ""},
	{http.MethodPatch, "/signers/{signer}", `{"name":"New","email":"new@example.com"}`},
	{http.MethodPost, "/signers/{signer}/link", ""},
}

func TestDocumentAPI_ForeignOrg404(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o, foreign := newOffice(t, app, "ann"), newOffice(t, app, "ann")
	app.useMail(t)
	draft := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", ""))
	sent := o.newPaper(t, o.owner, o.template, true, mailSigner("ann"))
	other := foreign.newPaper(t, foreign.owner, foreign.template, true, mailSigner("ann"))
	app.exec(t, `UPDATE document SET external_id = 'ours' WHERE id = $1`, draft.ID)

	before := app.data(t, "")
	for name, sender := range map[string]auth{"member": foreign.owner, "key": foreign.key} {
		for _, p := range []paper{draft, sent} {
			for _, r := range documentRequests {
				path := "/v1/documents/" + p.ID + strings.ReplaceAll(r.path, "{signer}", p.Signers[0].ID)
				if got := app.send(t, sender, r.method, path, r.body); got.status != http.StatusNotFound || got.Code != "not_found" {
					t.Errorf("%s: %s %s of a %s: %d %s, want 404", name, r.method, r.path, p.Status, got.status, got.body)
				}
			}
		}
		if list := app.papers(t, sender, ""); !slices.Equal(list.ids(), []string{other.ID}) {
			t.Errorf("%s: list = %v, want only the own document", name, list.ids())
		}
		for _, query := range []string{"template_id=" + o.template, "status=draft", "external_id=ours", "created_after=2000-01-01T00:00:00Z&status=draft"} {
			if list := app.papers(t, sender, query); len(list.Items) != 0 {
				t.Errorf("%s: list of %s = %v, want nothing of another organization", name, query, list.ids())
			}
		}
		body := `{"template_id":"` + o.template + `","signers":[` + linkSigner("ann", "") + `]}`
		app.assert(t, sender, http.MethodPost, "/v1/documents", body, http.StatusNotFound, "not_found")
	}
	// A signer of another document, also of the own organization, is not in this one.
	for _, signer := range []string{other.Signers[0].ID, draft.Signers[0].ID} {
		path := "/v1/documents/" + sent.ID + "/signers/" + signer
		app.assert(t, o.owner, http.MethodPatch, path, `{"name":"New","email":"new@example.com"}`, http.StatusNotFound, "not_found")
		app.assert(t, o.owner, http.MethodPost, path+"/link", "", http.StatusNotFound, "not_found")
		app.assert(t, o.owner, http.MethodPost, "/v1/documents/"+sent.ID+"/remind", `{"signer_ids":["`+signer+`"]}`, http.StatusNotFound, "not_found")
	}
	app.assertUnchanged(t, "foreign documents", "", before)
}

func TestDocuments_ViewerCannotSend(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	draft := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", ""))

	before := o.data(t, "")
	for _, send := range []string{"false", "true"} {
		body := `{"template_id":"` + o.template + `","send":` + send + `,"signers":[` + linkSigner("ann", "") + `]}`
		o.assert(t, o.viewer, http.MethodPost, "/v1/documents", body, http.StatusForbidden, "forbidden")
	}
	for _, r := range documentRequests {
		if r.method == http.MethodGet {
			continue
		}
		path := "/v1/documents/" + draft.ID + strings.ReplaceAll(r.path, "{signer}", draft.Signers[0].ID)
		o.assert(t, o.viewer, r.method, path, r.body, http.StatusForbidden, "forbidden")
	}
	o.assertUnchanged(t, "viewer", "", before)
	if got := o.paper(t, o.viewer, draft.ID); got.Title != "Contract" {
		t.Errorf("document = %+v, a viewer can read it", got)
	}
}

func TestDocuments_Create(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann", "bob")

	draft := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", ""), linkSigner("bob", ""))
	if draft.Status != "draft" || draft.Form != nil || draft.Signers[1].Position != 2 || draft.Signers[1].State != "waiting" {
		t.Errorf("draft = %+v", draft)
	}
	got := paperFrom(t, o.send(t, o.owner, http.MethodPost, "/v1/documents/"+draft.ID+"/send", ""), http.StatusOK)
	if got.Status != "sent" || got.Form == nil || got.Form.Title != "Contract" || got.Signers[0].State != "invited" || got.Signers[1].State != "waiting" {
		t.Errorf("sent = %+v", got)
	}
	if atOnce := o.newPaper(t, o.key, o.template, true, linkSigner("ann", ""), linkSigner("bob", "")); atOnce.Status != "sent" {
		t.Errorf("send:true = %+v", atOnce)
	}

	// The answer to the first request was lost.
	const chosen = "0b3f1d1e-5c52-4c5e-9d5e-0a4f3b0c1d2e"
	body := `{"id":"` + chosen + `","template_id":"` + o.template + `","signers":[` + linkSigner("ann", "") + `,` + linkSigner("bob", "") + `]}`
	for range 2 {
		if got := paperFrom(t, o.send(t, o.owner, http.MethodPost, "/v1/documents", body), http.StatusCreated); got.ID != chosen {
			t.Errorf("document = %+v, want the id of the client", got)
		}
	}
	if list := o.papers(t, o.owner, "").ids(); len(list) != 3 {
		t.Errorf("documents = %v, want one for the repeated request", list)
	}

	before := o.data(t, "")
	for name, r := range map[string]struct {
		body   string
		status int
		code   string
	}{
		"id is no UUID":       {`{"id":"1","template_id":"` + o.template + `"}`, http.StatusBadRequest, "validation_failed"},
		"nobody signs as bob": {`{"template_id":"` + o.template + `","send":true,"signers":[` + linkSigner("ann", "") + `]}`, http.StatusUnprocessableEntity, "fields_invalid"},
		"no mail server":      {`{"template_id":"` + o.template + `","send":true,"signers":[` + mailSigner("ann") + `,` + mailSigner("bob") + `]}`, http.StatusServiceUnavailable, "email_not_configured"},
		"no template":         {`{"title":"New"}`, http.StatusBadRequest, "validation_failed"},
		"no JSON":             {`x`, http.StatusBadRequest, "validation_failed"},
	} {
		if got := o.send(t, o.owner, http.MethodPost, "/v1/documents", r.body); got.status != r.status || got.Code != r.code {
			t.Errorf("%s: %d %s, want %d %s", name, got.status, got.body, r.status, r.code)
		}
	}
	rows := o.send(t, o.owner, http.MethodPost, "/v1/documents", `{"template_id":"`+o.template+`","signers":[`+linkSigner("ann", "")+`,`+linkSigner("bob", "b")+`]}`)
	if rows.status != http.StatusBadRequest || !strings.Contains(rows.body, "Signers[1].Email must be a valid email") {
		t.Errorf("wrong address: %d %s, want the row of the signer", rows.status, rows.body)
	}
	o.assertUnchanged(t, "refused documents", "", before)
}

func TestDocuments_Update(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann", "bob")
	p := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", "ann@example.com"), linkSigner("bob", "bob@example.com"))
	patch := func(body string) paper {
		t.Helper()
		return paperFrom(t, o.send(t, o.owner, http.MethodPatch, "/v1/documents/"+p.ID, body), http.StatusOK)
	}

	got := patch(`{"title":"Lease","message":"Hello","expires_at":"2100-01-02T03:04:05Z"}`)
	if got.Title != "Lease" || got.Message != "Hello" || got.ExpiresAt == nil || len(got.Signers) != 2 || got.Signers[1].Email != "bob@example.com" || got.TemplateID == nil {
		t.Errorf("new texts = %+v, want the rest as before", got)
	}
	got = patch(`{"message":null,"expires_at":null}`)
	if got.Title != "Lease" || got.Message != "" || got.ExpiresAt != nil {
		t.Errorf("null = %+v, want no message and no deadline", got)
	}
	got = patch(`{"signers":[{"role_id":"bob","delivery":"link"}]}`)
	if len(got.Signers) != 1 || got.Signers[0].RoleID != "bob" || got.Signers[0].Name != "" || got.Signers[0].Email != "" {
		t.Errorf("new signers = %+v, want nothing of the old ones", got.Signers)
	}
	got = patch(`{"form":{"title":"Own","roles":[{"id":"zoe","name":"Zoe"}]}}`)
	if got.TemplateID != nil || got.Form == nil || got.Form.Title != "Own" || got.Title != "Lease" {
		t.Errorf("own form = %+v, want it in place of the template", got)
	}
	if got = patch(`{"title":"Again"}`); got.Form == nil || got.Form.Title != "Own" || got.Title != "Again" {
		t.Errorf("title of an own form = %+v, want the same form", got)
	}
	if got = patch(`{"form":{"roles":[]}}`); got.Form == nil || got.Form.Title != "" {
		t.Errorf("another form = %+v, want nothing of the old one", got.Form)
	}
	if got = patch(`{"template_id":"` + o.template + `"}`); got.TemplateID == nil || got.Form != nil {
		t.Errorf("template again = %+v", got)
	}

	for _, body := range []string{``, `x`, `[]`, `{"title":1}`, `{"template_id":null}`} {
		o.assert(t, o.owner, http.MethodPatch, "/v1/documents/"+p.ID, body, http.StatusBadRequest, "validation_failed")
	}
	sent := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""), linkSigner("bob", ""))
	o.exec(t, `UPDATE template SET archived_at = now() WHERE id = $1`, o.template)
	o.assert(t, o.owner, http.MethodPatch, "/v1/documents/"+sent.ID, `{"title":"New"}`, http.StatusConflict, "already_sent")
}

func TestDocuments_SenderActions(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	mail := o.useMail(t)
	p := o.newPaper(t, o.owner, o.template, true, mailSigner("ann"))
	path := "/v1/documents/" + p.ID
	old := mail.One(t, "ann@example.com").Link(t, "/s/")

	for _, body := range []string{"", `{"signer_ids":["` + p.Signers[0].ID + `"]}`} {
		o.assert(t, o.owner, http.MethodPost, path+"/remind", body, http.StatusTooManyRequests, "too_soon")
	}
	signer := path + "/signers/" + p.Signers[0].ID
	o.assert(t, o.owner, http.MethodPatch, signer, `{"name":"Zoe"}`, http.StatusBadRequest, "validation_failed")
	got := o.send(t, o.owner, http.MethodPatch, signer, `{"name":"Zoe","email":"zoe@example.com"}`)
	if got.status != http.StatusOK || !strings.Contains(got.body, `"email":"zoe@example.com"`) || !strings.Contains(got.body, `"state":"invited"`) {
		t.Errorf("new address: %d %s", got.status, got.body)
	}
	if link := mail.One(t, "zoe@example.com").Link(t, "/s/"); link == old || link != o.token(t, o.owner, p, 0) {
		t.Errorf("link = %s, want a new one, the same as from /link", link)
	}

	o.assert(t, o.owner, http.MethodPost, path+"/void", "", http.StatusBadRequest, "validation_failed")
	if got := paperFrom(t, o.send(t, o.owner, http.MethodPost, path+"/void", `{"reason":"mistake"}`), http.StatusOK); got.Status != "voided" {
		t.Errorf("void = %+v", got)
	}
	o.assert(t, o.owner, http.MethodPost, path+"/remind", "", http.StatusGone, "voided")

	draft := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", ""))
	o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+draft.ID+"/signers/"+draft.Signers[0].ID+"/link", "", http.StatusConflict, "not_sent")
	o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+draft.ID+"/void", "", http.StatusOK, "")
}

func TestDocuments_File(t *testing.T) {
	o := newOffice(t, appWithFiles(t), "ann", "bob")
	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""), linkSigner("bob", ""))
	path := "/v1/documents/" + p.ID + "/file"
	o.signPaper(t, o.token(t, o.owner, p, 0), "ann")
	o.assert(t, o.viewer, http.MethodGet, path, "", http.StatusConflict, "file_not_ready")
	o.signPaper(t, o.token(t, o.owner, p, 1), "bob")
	o.runJobs(t)

	first := o.send(t, o.viewer, http.MethodGet, path, "")
	assertQR(t, "viewer", first, p.ID)
	o.exec(t, `UPDATE template SET name = 'Changed', content = '{"version":1}', archived_at = now() WHERE id = $1`, o.template)
	// PostgreSQL reads an id also in upper case and without hyphens. The PDF is still one file.
	for _, id := range []string{p.ID, strings.ToUpper(p.ID), strings.ReplaceAll(p.ID, "-", "")} {
		if got := o.send(t, o.key, http.MethodGet, "/v1/documents/"+id+"/file", ""); got.status != http.StatusOK || got.body != first.body {
			t.Errorf("%s: %d, the same file = %t", id, got.status, got.body == first.body)
		}
	}
	o.assertFinishedFiles(t, 1)
	o.assert(t, as(t, testutil.User2, ""), http.MethodGet, path, "", http.StatusNotFound, "not_found")
}
