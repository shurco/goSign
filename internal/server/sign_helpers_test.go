package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// signRoute is a route of a signer with a valid body.
type signRoute struct{ method, action, body string }

var signRoutes = []signRoute{
	{http.MethodGet, "", ""},
	{http.MethodPut, "/draft", `{"values":{}}`},
	{http.MethodPost, "/identify", `{"name":"Ann","email":"ann@example.com"}`},
	{http.MethodPost, "/open", ""},
	{http.MethodPost, "/complete", `{"values":{},"consent":{"version":"x","locale":"en"}}`},
	{http.MethodPost, "/decline", `{"reason":"no"}`},
	{http.MethodGet, "/file", ""},
	{http.MethodGet, "/document", ""},
	{http.MethodGet, "/logo", ""},
}

// signer sends a request of the signer with the token. No cache may keep the answer, whatever it is.
func (a accessApp) signer(t *testing.T, token, method, action, body string, headers ...string) answer {
	t.Helper()

	got := a.send(t, auth{}, method, "/v1/sign/"+token+action, body, headers...)
	if cache, referrer := got.header.Get("Cache-Control"), got.header.Get("Referrer-Policy"); !strings.HasPrefix(cache, "no-store") || referrer != "no-referrer" {
		t.Errorf("%s %s: %d with Cache-Control %q and Referrer-Policy %q", method, action, got.status, cache, referrer)
	}
	return got
}

func (a accessApp) assertSigner(t *testing.T, step, token, method, action, body string, wantStatus int, wantCode string) {
	t.Helper()
	assertAnswer(t, step, a.signer(t, token, method, action, body), wantStatus, wantCode)
}

// signPage is the answer of GET /v1/sign/:token.
type signPage struct {
	State  string `json:"state"`
	Title  string `json:"title"`
	Sender struct {
		Organization string `json:"organization"`
	} `json:"sender"`
	Me struct {
		State string `json:"state"`
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"me"`
	Form    json.RawMessage `json:"form"`
	Answers map[string]any  `json:"answers"`
	Draft   map[string]any  `json:"draft"`
	Consent struct {
		Version string            `json:"version"`
		Texts   map[string]string `json:"texts"`
	} `json:"consent"`
}

func (a accessApp) signPage(t *testing.T, token string) signPage {
	t.Helper()

	got := a.signer(t, token, http.MethodGet, "", "")
	var page signPage
	if err := json.Unmarshal(got.Data, &page); err != nil || got.status != http.StatusOK {
		t.Fatalf("page of the signer: %d %s", got.status, got.body)
	}
	return page
}

// signAnswer signs as the page does. The answer goes into the field of newContract.
func (a accessApp) signAnswer(t *testing.T, token, role, text string) answer {
	t.Helper()

	version := a.signPage(t, token).Consent.Version // empty if it is not the turn of the signer
	body := fmt.Sprintf(`{"values":{"field-%s":%q},"consent":{"version":%q,"locale":"en"}}`, role, text, version)
	return a.signer(t, token, http.MethodPost, "/complete", body)
}
