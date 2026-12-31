package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/internal/testutil"
)

// paper is a document of /v1/documents.
type paper struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Message    string  `json:"message"`
	Status     string  `json:"status"`
	Sealed     bool    `json:"sealed"`
	TemplateID *string `json:"template_id"`
	ExpiresAt  *string `json:"expires_at"`
	Form       *struct {
		Title string `json:"title"`
	} `json:"form"`
	Signers []paperSigner `json:"signers"`
}

type paperSigner struct {
	ID       string `json:"id"`
	RoleID   string `json:"role_id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Position int    `json:"position"`
	State    string `json:"state"`
}

func paperFrom(t *testing.T, got answer, status int) paper {
	t.Helper()

	var p paper
	if err := json.Unmarshal(got.Data, &p); err != nil || got.status != status {
		t.Fatalf("document: %d %s, %v, want %d", got.status, got.body, err, status)
	}
	return p
}

// newContract makes the template "Contract". It has one page and a required text field "field-<role>"
// for every role.
func (a accessApp) newContract(t *testing.T, sender auth, roles ...string) string {
	t.Helper()

	id := a.newTemplate(t, sender)
	page := a.newPage(t, id)
	var fields, submitters []string
	for i, role := range roles {
		submitters = append(submitters, fmt.Sprintf(`{"id":%q,"name":%q}`, role, role))
		fields = append(fields, fmt.Sprintf(`{"id":"field-%s","submitter_id":%q,"name":"Name","type":"text","required":true,
			"areas":[{"attachment_id":%q,"page":0,"x":0.1,"y":%g,"w":0.2,"h":0.1}]}`, role, role, page, 0.1+0.2*float64(i)))
	}
	a.exec(t, `UPDATE template SET name = 'Contract', schema = $2, fields = $3, submitters = $4 WHERE id = $1`,
		id, fmt.Sprintf(`[{"attachment_id":%q,"name":"Page"}]`, page), "["+strings.Join(fields, ",")+"]", "["+strings.Join(submitters, ",")+"]")
	return id
}

// newPage stores a page for the template, with the bytes of a page of the fixtures, and returns its id.
func (a accessApp) newPage(t *testing.T, template string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("../../fixtures/files", testutil.AdminUser.OrganizationID, fixtureAttachment[:2], fixtureAttachment))
	if err != nil {
		t.Fatalf("read the page: %v", err)
	}
	var org string
	if err := a.pool.QueryRow(t.Context(), `SELECT organization_id FROM template WHERE id = $1`, template).Scan(&org); err != nil {
		t.Fatalf("read the template: %v", err)
	}
	page, err := a.fileStore(0).Put(t.Context(), a.pool, files.In{
		OrgID: org, Kind: files.KindPage, MIME: "application/pdf", Data: data, Width: 595, Height: 842,
	})
	if err != nil {
		t.Fatalf("put the page: %v", err)
	}
	return page.ID
}

// linkSigner is a signer who gets no email.
func linkSigner(role, email string) string {
	return fmt.Sprintf(`{"role_id":%q,"name":"Signer %s","email":%q,"delivery":"link"}`, role, role, email)
}

// mailSigner is a signer with the address <role>@example.com, who gets emails.
func mailSigner(role string) string {
	return fmt.Sprintf(`{"role_id":%q,"name":"Signer %s","email":"%s@example.com","delivery":"email"}`, role, role, role)
}

// newPaper makes a document that is sent at once, or a draft.
func (a accessApp) newPaper(t *testing.T, sender auth, template string, send bool, signers ...string) paper {
	t.Helper()

	body := fmt.Sprintf(`{"template_id":%q,"send":%t,"signers":[%s]}`, template, send, strings.Join(signers, ","))
	return paperFrom(t, a.send(t, sender, http.MethodPost, "/v1/documents", body), http.StatusCreated)
}

func (a accessApp) paper(t *testing.T, sender auth, id string) paper {
	t.Helper()
	return paperFrom(t, a.send(t, sender, http.MethodGet, "/v1/documents/"+id, ""), http.StatusOK)
}

// token asks for the link of a signer and returns the secret part.
func (a accessApp) token(t *testing.T, sender auth, p paper, signer int) string {
	t.Helper()

	got := a.send(t, sender, http.MethodPost, "/v1/documents/"+p.ID+"/signers/"+p.Signers[signer].ID+"/link", "")
	var data struct {
		Link string `json:"link"`
	}
	if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusOK || !strings.HasPrefix(data.Link, testAppURL+"/s/") {
		t.Fatalf("link: %d %s", got.status, got.body)
	}
	return strings.TrimPrefix(data.Link, testAppURL+"/s/")
}

// office is an app with an organization where User1 is the owner and User2 a viewer, and with a
// contract for the roles.
type office struct {
	accessApp
	org, template      string
	owner, viewer, key auth
}

func newOffice(t *testing.T, app accessApp, roles ...string) office {
	t.Helper()

	o := office{accessApp: app, org: app.organization(t, "viewer")}
	o.owner, o.viewer, o.key = as(t, testutil.User1, o.org), as(t, testutil.User2, o.org), app.asKey(t, o.org)
	o.template = app.newContract(t, o.owner, roles...)
	return o
}

// signPaper signs with "Answer of <role>".
func (a accessApp) signPaper(t *testing.T, token, role string) {
	t.Helper()

	service := signing.New(a.pool, signing.Options{AppURL: testAppURL})
	view, err := service.View(t.Context(), token)
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	err = service.Complete(t.Context(), token, signing.CompleteInput{
		Values: map[string]any{"field-" + role: "Answer of " + role}, Consent: signing.Consent{Version: view.Consent.Version, Locale: "en"},
	}, signing.Meta{IP: "192.0.2.7", Location: "Paris, France"})
	if err != nil {
		t.Fatalf("sign as %s: %v", role, err)
	}
}
