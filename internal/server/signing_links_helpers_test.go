package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

type link struct {
	ID   string `json:"submitter_id"`
	Slug string `json:"slug"`
}

// document is a document of /v1/signing-links.
type document struct {
	ID    string `json:"submission_id"`
	Links []link `json:"links"`
}

// newSignable creates a template with one signer.
func (a accessApp) newSignable(t *testing.T, sender auth) string {
	t.Helper()
	return a.newContract(t, sender, "first")
}

// newDocument creates a document that all signers can sign at the same time. The template of the
// fixtures needs useFixturePages.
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

func (a accessApp) newLinks(t *testing.T, sender auth, template, mode string, signers ...string) document {
	t.Helper()

	body := fmt.Sprintf(`{"template_id":%q,"signing_mode":%q,"submitters":[%s]}`, template, mode, strings.Join(signers, ","))
	got := a.send(t, sender, http.MethodPost, "/v1/signing-links", body)
	var created document
	if err := json.Unmarshal(got.Data, &created); err != nil || got.status != http.StatusCreated || len(created.Links) != len(signers) {
		t.Fatalf("create document: %d %s", got.status, got.body)
	}
	return created
}

// pixel is a drawn signature.
const pixel = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

// signFields answers every field of newContract with the roles first and second, and of the template of
// the fixtures. The server takes the ones of the signer.
const signFields = `"field-first":"b","field-second":"b","4a3955e5-72bc-4f54-8670-7f1b751c7faa":"b","34874b46-5b2d-443a-a917-47277b2ccaf8":"` + pixel +
	`","b5167ed9-bbf5-4756-bd30-0f9b823ed592":"` + pixel + `","d4036f37-0ed9-426f-ae87-21f9409ca92a":"` + pixel + `"`

// oldPage is the answer of GET /v1/public/sign/:slug.
type oldPage struct {
	Template  map[string]any `json:"template"`
	Submitter map[string]any `json:"submitter"`
	Status    string         `json:"submission_status"`
	Answers   map[string]any `json:"answers"`
	Consent   struct {
		Version string            `json:"version"`
		Texts   map[string]string `json:"texts"`
	} `json:"consent"`
}

func (a accessApp) oldPage(t *testing.T, slug string) oldPage {
	t.Helper()

	got := a.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+slug, "")
	var page oldPage
	if err := json.Unmarshal(got.Data, &page); err != nil || got.status != http.StatusOK {
		t.Fatalf("page of the signer: %d %s", got.status, got.body)
	}
	return page
}

// sign sends an action of the old signing page.
func (a accessApp) sign(t *testing.T, slug, action string, headers ...string) answer {
	t.Helper()

	var page struct {
		Consent struct {
			Version string `json:"version"`
		} `json:"consent"`
	}
	if action == "complete" { // the version is empty if it is not the turn of the signer
		_ = json.Unmarshal(a.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+slug, "").Data, &page)
	}
	body := fmt.Sprintf(`{"name":"Signer","email":"signer@example.com","reason":"no","fields":{%s},"consent":{"version":%q,"locale":"en"}}`, signFields, page.Consent.Version)
	return a.send(t, auth{}, http.MethodPost, "/v1/public/sign/"+slug+"/"+action, body, headers...)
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
	for _, table := range []string{"document", "signer", "document_event", "submission", "submitter", "event"} {
		text.WriteString(data[table] + "\n")
	}
	return text.String()
}

// oldDocument is a submission of the administrator with three signers, 0@example.com to 2@example.com.
// Only the routes of /v1/submissions and /v1/submitters know it, and it goes with them.
func (a accessApp) oldDocument(t *testing.T, mode models.SigningMode) document {
	t.Helper()

	doc := document{ID: uuid.NewString()}
	a.exec(t, `
		INSERT INTO submission (id, template_id, created_by_user_id, slug, source, submitters_order, preferences, organization_id)
		VALUES ($1, $2, $3, gen_random_uuid(), 'api', '0', jsonb_build_object('signing_mode', $4::text), $5)
	`, doc.ID, fixtureTemplate, testutil.AdminUser.ID, mode, testutil.AdminUser.OrganizationID)
	for i := range 3 {
		signer := link{ID: uuid.NewString(), Slug: uuid.NewString()}
		a.exec(t, `INSERT INTO submitter (id, submission_id, name, email, slug, metadata) VALUES ($1, $2, 'Ann', $3, $4, jsonb_build_object('order', $5::int))`,
			signer.ID, doc.ID, fmt.Sprintf("%d@example.com", i), signer.Slug, i)
		doc.Links = append(doc.Links, signer)
	}
	return doc
}

// events returns "type resource_type resource_id actor" of the stored events of submissions, sorted.
func (a accessApp) events(t *testing.T) []string {
	t.Helper()

	rows, err := a.pool.Query(t.Context(), `SELECT concat_ws(' ', type, resource_type, resource_id, actor_id) FROM event`)
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	events, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	slices.Sort(events)
	return events
}
