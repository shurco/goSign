package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/testutil"
)

// link is a signer with the secret part of their link.
type link struct{ ID, Slug string }

// document is a sent document with the links of its signers, in the order that they were named.
type document struct {
	ID    string
	Links []link
}

// newSignable creates a template with one signer.
func (a accessApp) newSignable(t *testing.T, sender auth) string {
	t.Helper()
	return a.newContract(t, sender, "first")
}

// newDocument creates a document that all signers can sign at the same time. The template of the
// fixtures needs useFixtureFiles.
func (a accessApp) newDocument(t *testing.T, sender auth, template string, signers int) document {
	t.Helper()
	return a.newLinks(t, sender, template, "parallel", slices.Repeat([]string{`{"name":"Signer"}`}, signers)...)
}

// newContacts is newDocument for three signers with the addresses 0@example.com to 2@example.com. The
// first one has a phone too. No user is the author, so nobody else gets a message.
func (a accessApp) newContacts(t *testing.T) document {
	t.Helper()
	return a.newLinks(t, a.asKey(t, testutil.AdminUser.OrganizationID), fixtureTemplate, "parallel",
		`{"name":"Ann","email":"0@example.com","phone":"+15550101"}`, `{"name":"Ann","email":"1@example.com"}`, `{"name":"Ann","email":"2@example.com"}`)
}

// newLinks sends a document. The signers are given in the order of the roles of the template, each as
// {"name","email","phone"}. They sign one after another unless the mode is "parallel". Who has an address
// gets the link by email if email is configured.
func (a accessApp) newLinks(t *testing.T, sender auth, template, mode string, signers ...string) document {
	t.Helper()
	return a.newLinksFrom(t, nil, sender, template, mode, signers...)
}

// newLinksFrom is newLinks with headers of the request that creates the document.
func (a accessApp) newLinksFrom(t *testing.T, headers []string, sender auth, template, mode string, signers ...string) document {
	t.Helper()

	var roles []string
	err := a.pool.QueryRow(t.Context(), `
		SELECT array_agg(role->>'id' ORDER BY place) FROM template, jsonb_array_elements(content->'roles') WITH ORDINALITY AS r(role, place)
		WHERE id = $1
	`, template).Scan(&roles)
	if err != nil || len(roles) != len(signers) {
		t.Fatalf("roles of the template: %q, %v, want %d", roles, err, len(signers))
	}
	canMail, _ := mail.Ready(t.Context()) // with unreadable settings nothing can be sent, and the links still work

	in := make([]map[string]any, len(signers))
	for i, raw := range signers {
		if err := json.Unmarshal([]byte(raw), &in[i]); err != nil {
			t.Fatalf("signer %s: %v", raw, err)
		}
		in[i]["role_id"], in[i]["position"], in[i]["delivery"] = roles[i], i+1, "link"
		if mode == "parallel" {
			in[i]["position"] = 1
		}
		if email, _ := in[i]["email"].(string); canMail && email != "" {
			in[i]["delivery"] = "email"
		}
	}
	body, err := json.Marshal(map[string]any{"template_id": template, "send": true, "signers": in})
	if err != nil {
		t.Fatal(err)
	}
	p := paperFrom(t, a.send(t, sender, http.MethodPost, "/v1/documents", string(body), headers...), http.StatusCreated)

	doc := document{ID: p.ID}
	for _, role := range roles {
		i := slices.IndexFunc(p.Signers, func(s paperSigner) bool { return s.RoleID == role })
		doc.Links = append(doc.Links, link{ID: p.Signers[i].ID, Slug: a.token(t, sender, p, i)})
	}
	return doc
}

// pixel is a drawn signature.
const pixel = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

// signFields answers every field of newContract with the roles first and second, and of the template of
// the fixtures. The server takes the ones of the signer.
const signFields = `"field-first":"b","field-second":"b","4a3955e5-72bc-4f54-8670-7f1b751c7faa":"b","34874b46-5b2d-443a-a917-47277b2ccaf8":"` + pixel +
	`","b5167ed9-bbf5-4756-bd30-0f9b823ed592":"` + pixel + `","d4036f37-0ed9-426f-ae87-21f9409ca92a":"` + pixel + `"`

// sign sends an action of the signing page. Every action gets the same body, each takes its own part of it.
func (a accessApp) sign(t *testing.T, slug, action string, headers ...string) answer {
	t.Helper()

	var page signPage
	if action == "complete" { // the version is empty if it is not the turn of the signer
		_ = json.Unmarshal(a.send(t, auth{}, http.MethodGet, "/v1/sign/"+slug, "").Data, &page)
	}
	body := fmt.Sprintf(`{"name":"Signer","email":"signer@example.com","reason":"no","values":{%s},"consent":{"version":%q,"locale":"en"}}`, signFields, page.Consent.Version)
	return a.send(t, auth{}, http.MethodPost, "/v1/sign/"+slug+"/"+action, body, headers...)
}

func (a accessApp) signAll(t *testing.T, doc document) {
	t.Helper()

	for i, signer := range doc.Links {
		if got := a.sign(t, signer.Slug, "complete"); got.status != http.StatusOK {
			t.Fatalf("signer %d: %d %s", i, got.status, got.body)
		}
	}
}

// documentData is everything the server stores about documents, to see that nothing changed.
func (a accessApp) documentData(t *testing.T) string {
	t.Helper()

	var text strings.Builder
	data := a.data(t, "")
	for _, table := range []string{"document", "signer", "document_event"} {
		text.WriteString(data[table] + "\n")
	}
	return text.String()
}
