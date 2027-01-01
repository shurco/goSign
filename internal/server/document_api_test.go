package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// paperIn makes a document with one signer in the asked state.
func (o office) paperIn(t *testing.T, state string) paper {
	t.Helper()

	p := o.newPaper(t, o.owner, o.template, state != "draft", linkSigner("ann", ""))
	switch state {
	case "completed":
		o.signPaper(t, o.token(t, o.owner, p, 0), "ann")
	case "declined":
		if got := o.sign(t, o.token(t, o.owner, p, 0), "decline"); got.status != http.StatusOK {
			t.Fatalf("decline: %d %s", got.status, got.body)
		}
	case "expired":
		o.exec(t, `UPDATE document SET status = 'expired', finished_at = now() WHERE id = $1`, p.ID)
	case "voided":
		o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+p.ID+"/void", `{"reason":"mistake"}`, http.StatusOK, "")
	}
	if got := o.paper(t, o.owner, p.ID); got.Status != state {
		t.Fatalf("document is %s, want %s", got.Status, state)
	}
	return p
}

type outcome struct {
	status int
	code   string
}

// Every action in every state. A refused send or void also says which state the document is in.
func TestDocumentAPI_StateMatrix(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")

	states := []string{"draft", "sent", "completed", "declined", "expired", "voided"}
	var (
		done         = outcome{http.StatusOK, ""}
		notSent      = outcome{http.StatusConflict, "not_sent"}
		alreadySent  = outcome{http.StatusConflict, "already_sent"}
		completed    = outcome{http.StatusConflict, "completed"}
		declined     = outcome{http.StatusConflict, "declined"}
		expired      = outcome{http.StatusConflict, "expired"}
		voided       = outcome{http.StatusConflict, "voided"}
		goneExpired  = outcome{http.StatusGone, "expired"}
		goneVoided   = outcome{http.StatusGone, "voided"}
		noFile       = outcome{http.StatusConflict, "file_not_ready"}
		noEmail      = outcome{http.StatusConflict, "signer_no_email"}
		openDocument = []outcome{done, done, completed, declined, goneExpired, goneVoided}
	)
	for name, r := range map[string]struct {
		method, path, body string
		want               []outcome // in the order of states
	}{
		"send":          {http.MethodPost, "/send", "", []outcome{done, alreadySent, completed, declined, expired, voided}},
		"void":          {http.MethodPost, "/void", `{"reason":"no"}`, []outcome{done, done, completed, declined, expired, voided}},
		"remind":        {http.MethodPost, "/remind", "", []outcome{notSent, noEmail, completed, declined, goneExpired, goneVoided}},
		"seal":          {http.MethodPost, "/seal", "", []outcome{noFile, noFile, {http.StatusAccepted, ""}, noFile, noFile, noFile}},
		"file":          {http.MethodGet, "/file", "", []outcome{noFile, noFile, noFile, noFile, noFile, noFile}},
		"link":          {http.MethodPost, "/signers/{signer}/link", "", []outcome{notSent, done, done, done, done, done}},
		"update signer": {http.MethodPatch, "/signers/{signer}", `{"name":"New","email":"new@example.com"}`, []outcome{notSent, done, completed, declined, goneExpired, goneVoided}},
		"own data":      {http.MethodPatch, "", `{"external_id":"x"}`, openDocument},
		"title":         {http.MethodPatch, "", `{"title":"New"}`, []outcome{done, alreadySent, completed, declined, goneExpired, goneVoided}},
	} {
		for i, state := range states {
			p := o.paperIn(t, state)
			path := "/v1/documents/" + p.ID + strings.ReplaceAll(r.path, "{signer}", p.Signers[0].ID)
			got, want := o.send(t, o.owner, r.method, path, r.body), r.want[i]
			if got.status != want.status || got.Code != want.code {
				t.Errorf("%s of a %s document: %d %s, want %d %q", name, state, got.status, got.body, want.status, want.code)
				continue
			}
			if (name == "send" || name == "void") && want.status == http.StatusConflict {
				var data struct {
					Status string `json:"status"`
				}
				if err := json.Unmarshal(got.Data, &data); err != nil || data.Status != state {
					t.Errorf("%s of a %s document: %s, want the state in data.status", name, state, got.body)
				}
			}
		}
	}
}

// The deadline has passed and no job has stored it yet: the void does, and answers with the new state.
func TestDocumentAPI_VoidOverdue(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	p := o.paperIn(t, "sent")
	o.exec(t, `UPDATE document SET expires_at = now() - interval '1 hour' WHERE id = $1`, p.ID)

	got := o.send(t, o.owner, http.MethodPost, "/v1/documents/"+p.ID+"/void", `{"reason":"late"}`)

	if got.status != http.StatusConflict || got.Code != "expired" || !strings.Contains(got.body, `"status":"expired"`) {
		t.Errorf("void: %d %s, want 409 expired with the state", got.status, got.body)
	}
	if after := o.paper(t, o.owner, p.ID); after.Status != "expired" {
		t.Errorf("status = %s, want expired", after.Status)
	}
}

func TestUpdateSigner_RevokesOldLink(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	p := o.paperIn(t, "sent")

	old := o.token(t, o.owner, p, 0)
	if again := o.token(t, o.owner, p, 0); again != old {
		t.Error("asking for the link changed it")
	}
	o.assert(t, auth{}, http.MethodGet, "/v1/sign/"+old, "", http.StatusOK, "")

	o.assert(t, o.owner, http.MethodPatch, "/v1/documents/"+p.ID+"/signers/"+p.Signers[0].ID,
		`{"name":"Zoe","email":"zoe@example.com"}`, http.StatusOK, "")

	o.assert(t, auth{}, http.MethodGet, "/v1/sign/"+old, "", http.StatusNotFound, "not_found")
	next := o.token(t, o.owner, p, 0)
	if next == old {
		t.Error("the link is the old one")
	}
	o.assert(t, auth{}, http.MethodGet, "/v1/sign/"+next, "", http.StatusOK, "")
}

func TestDocumentAPI_Filters(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	other := o.newContract(t, o.owner, "ann")
	create := func(template, externalID string, send bool) (id, createdAt string) {
		t.Helper()
		body := fmt.Sprintf(`{"template_id":%q,"send":%t,"external_id":%q,"signers":[%s]}`,
			template, send, externalID, linkSigner("ann", ""))
		got := o.send(t, o.owner, http.MethodPost, "/v1/documents", body)
		var data struct {
			ID        string `json:"id"`
			CreatedAt string `json:"created_at"`
		}
		if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusCreated {
			t.Fatalf("create: %d %s", got.status, got.body)
		}
		return data.ID, data.CreatedAt
	}
	first, firstAt := create(o.template, "crm-1", false)
	second, _ := create(other, "crm-2", true)
	third, _ := create(other, "crm-1", true)

	for query, want := range map[string][]string{
		"status=draft":                                   {first},
		"status=sent":                                    {third, second},
		"external_id=crm-1":                              {third, first},
		"external_id=crm-1&status=sent":                  {third},
		"external_id=crm":                                {},
		"template_id=" + other:                           {third, second},
		"created_after=" + url.QueryEscape(firstAt):      {third, second},
		"template_id=" + strings.ToUpper(o.template):     {first},
		"status=voided":                                  {},
		"group=draft&status=sent":                        {},
		"external_id=crm-1&template_id=" + other + "&q=": {third},
	} {
		if got := o.papers(t, o.owner, query).ids(); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", query, got, want)
		}
	}
	for _, query := range []string{"status=open", "template_id=1", "created_after=2027-01-01", "created_after=x"} {
		o.assert(t, o.owner, http.MethodGet, "/v1/documents?"+query, "", http.StatusBadRequest, "validation_failed")
	}
}

// ownData is what a program keeps with its document.
type ownData struct {
	Status     string         `json:"status"`
	ExternalID string         `json:"external_id"`
	Metadata   map[string]any `json:"metadata"`
	ExpiresAt  *string        `json:"expires_at"`
}

func TestDocumentAPI_OwnData(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	patch := func(id, body string) ownData {
		t.Helper()
		got := o.send(t, o.owner, http.MethodPatch, "/v1/documents/"+id, body)
		var data ownData
		if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusOK {
			t.Fatalf("PATCH %s: %d %s", body, got.status, got.body)
		}
		return data
	}
	reminders := func() (n int) {
		t.Helper()
		if err := o.pool.QueryRow(t.Context(), `SELECT count(*) FROM job WHERE kind = 'signer.remind'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	for _, state := range []string{"draft", "sent"} {
		p := o.paperIn(t, state)
		before := patch(p.ID, `{"external_id":"a","metadata":{"one":1}}`)
		planned := reminders()

		got := patch(p.ID, `{"metadata":{"two":2}}`)
		if got.ExternalID != "a" || !reflect.DeepEqual(got.Metadata, map[string]any{"two": 2.0}) {
			t.Errorf("%s: %+v, want the new object alone and the external_id as before", state, got)
		}
		got = patch(p.ID, `{"external_id":"b"}`)
		if got.ExternalID != "b" || len(got.Metadata) != 1 || !reflect.DeepEqual(got.ExpiresAt, before.ExpiresAt) {
			t.Errorf("%s: %+v, want the rest as before", state, got)
		}
		if got = patch(p.ID, `{"external_id":null,"metadata":null}`); got.ExternalID != "" || got.Metadata != nil {
			t.Errorf("%s: %+v, want null to clear both", state, got)
		}
		if reminders() != planned {
			t.Errorf("%s: reminders were planned again for a change of the data", state)
		}
		for _, body := range []string{
			`{"external_id":"` + strings.Repeat("x", 256) + `"}`,
			`{"metadata":{"big":"` + strings.Repeat("x", 17<<10) + `"}}`,
			`{"metadata":[1]}`,
		} {
			o.assert(t, o.owner, http.MethodPatch, "/v1/documents/"+p.ID, body, http.StatusBadRequest, "validation_failed")
		}
	}
}

// instant reads a time, because the two answers can write one moment with another offset.
func instant(value any) any {
	if text, ok := value.(string); ok {
		if at, err := time.Parse(time.RFC3339, text); err == nil {
			return at.UnixMicro()
		}
	}
	return value
}

// A document and a signer have the same fields with the same values in the list and alone.
func TestDocumentAPI_OneShape(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	p := o.paperIn(t, "completed")

	var list struct {
		Items []map[string]any `json:"items"`
	}
	var alone map[string]any
	for path, into := range map[string]any{"/v1/documents": &list, "/v1/documents/" + p.ID: &alone} {
		got := o.send(t, o.owner, http.MethodGet, path, "")
		if err := json.Unmarshal(got.Data, into); err != nil || got.status != http.StatusOK {
			t.Fatalf("%s: %d %s", path, got.status, got.body)
		}
	}
	same := func(what string, inList, single map[string]any, own ...string) {
		t.Helper()
		for key, value := range inList {
			if !slices.Contains(own, key) && !reflect.DeepEqual(instant(value), instant(single[key])) {
				t.Errorf("%s: %s is %v in the list and %v alone", what, key, value, single[key])
			}
		}
		for key := range single {
			if _, found := inList[key]; !found && !slices.Contains(own, key) {
				t.Errorf("%s: the list has no %s", what, key)
			}
		}
	}
	item := list.Items[0]
	same("document", item, alone, "last_event", "signers", "form", "timezone")
	same("signer", item["signers"].([]any)[0].(map[string]any), alone["signers"].([]any)[0].(map[string]any), "is_me", "method", "files")
}
