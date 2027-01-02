package signing

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var (
	user1  = authz.Principal{Kind: authz.KindUser, UserID: testutil.User1.ID, OrgID: testutil.User1.OrganizationID, Role: authz.RoleOwner}
	user2  = authz.Principal{Kind: authz.KindUser, UserID: testutil.User2.ID, OrgID: testutil.User2.OrganizationID, Role: authz.RoleOwner}
	apiKey = authz.Principal{Kind: authz.KindAPIKey, OrgID: testutil.User1.OrganizationID, KeyID: "key-1"}
)

// desk is where User1 makes documents. The organization has a template with one page and a text
// field for each role.
type desk struct {
	testDB
	service  *Service
	template string
	page     string // the id of its file
	now      time.Time
}

func newDesk(t *testing.T, roles ...string) *desk {
	t.Helper()

	pool := testutil.NewTestDB(t)
	queries.New(pool) // mail.Ready reads the settings there
	d := &desk{testDB: testDB{t, pool}, page: uuid.NewV4().String(), now: time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)}
	d.service = New(pool, Options{AppURL: "https://app.example.com", Now: func() time.Time { return d.now }})
	sum := sha256.Sum256([]byte("the first page"))
	err := queries.NewFileQueries(pool).AddFile(t.Context(), user1.OrgID, queries.File{
		ID: d.page, Kind: files.KindPage, Backend: "local", Key: "the-page", SHA256: sum[:], Size: 14, MIME: "application/pdf", Width: 612, Height: 792,
	})
	if err != nil {
		t.Fatal(err)
	}

	var signers, fields []string
	for _, role := range roles {
		signers = append(signers, fmt.Sprintf(`{"id":%q,"name":%q}`, role, role))
		fields = append(fields, fmt.Sprintf(`{"id":"field-%s","type":"text","name":"Name","role_id":%q,"places":[{"page_id":%q,"w":0.1,"h":0.1}]}`, role, role, d.page))
	}
	d.template = d.text(`
		INSERT INTO template (slug, name, source, organization_id, content)
		VALUES ('contract', 'Contract', 'web', $1, $2) RETURNING id::text
	`, user1.OrgID, fmt.Sprintf(`{"version":1,"roles":[%s],"pages":[{"id":%q,"file_id":%q,"name":"First page"}],"fields":[%s]}`,
		strings.Join(signers, ","), d.page, d.page, strings.Join(fields, ",")))
	return d
}

// givePage makes the page a file of another organization.
func (d *desk) givePage(orgID string) {
	d.t.Helper()
	d.exec(`UPDATE file SET organization_id = $2 WHERE id = $1`, d.page, orgID)
}

// input is a document from the template for signers who get a link.
func (d *desk) input(roles ...string) CreateInput {
	in := CreateInput{TemplateID: d.template}
	for _, role := range roles {
		in.Signers = append(in.Signers, SignerInput{RoleID: role, Name: "Signer " + role, Delivery: "link"})
	}
	return in
}

// mailInput is input for signers who get emails.
func (d *desk) mailInput(roles ...string) CreateInput {
	in := d.input(roles...)
	for i := range in.Signers {
		in.Signers[i].Delivery, in.Signers[i].Email = deliveryEmail, in.Signers[i].RoleID+"@example.com"
	}
	return in
}

// useMail saves the settings of a mail server on this machine.
func (d *desk) useMail(port int) {
	d.t.Helper()

	_, err := queries.NewSettingQueries(d.pool).PatchGlobalSetting(d.t.Context(), "smtp", map[string]any{
		"provider": "smtp", "smtp_host": "127.0.0.1", "smtp_port": strconv.Itoa(port),
		"smtp_tls": "none", "smtp_auth": "none", "from_email": "from@example.com",
	}, "email")
	if err != nil {
		d.t.Fatal(err)
	}
	previous := config.Data().AppURL
	config.Data().AppURL = "https://app.example.com"
	d.t.Cleanup(func() { config.Data().AppURL = previous })
}

// onJob registers the handler of a kind of jobs. The app does it in internal/worker/handlers, which
// this package cannot import.
func onJob[P any](kind string, run func(ctx context.Context, jobID string, payload P) error) {
	jobs.Register(kind, func(ctx context.Context, job jobs.Job) error {
		var payload P
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			return err
		}
		return run(ctx, job.ID, payload)
	})
}

// ownForm is a form of a document without a template, with one signer "ann".
func (d *desk) ownForm(fileID string) *docform.Form {
	return &docform.Form{
		Title: "Own form", Roles: []docform.Role{{ID: "ann", Name: "Ann"}},
		Pages: []docform.Page{{ID: "p1", FileID: fileID, SHA256: "a hash from the client"}},
		Fields: []docform.Field{{
			ID: "name", Type: docform.TypeText, RoleID: "ann", Places: []docform.Place{{PageID: "p1", W: 0.1, H: 0.1}},
		}},
	}
}

func (d *desk) create(in CreateInput) *Document {
	d.t.Helper()

	doc, err := d.service.Create(d.t.Context(), user1, in, Meta{})
	if err != nil {
		d.t.Fatalf("create: %v", err)
	}
	return doc
}

func (d *desk) send(docID string) *Document {
	d.t.Helper()

	if err := d.service.Send(d.t.Context(), user1, docID, Meta{IP: "192.0.2.1"}); err != nil {
		d.t.Fatalf("send: %v", err)
	}
	return d.load(docID)
}

func (d *desk) load(docID string) *Document {
	d.t.Helper()

	doc, err := loadDocument(d.t.Context(), d.pool, user1.OrgID, docID)
	if err != nil {
		d.t.Fatalf("load: %v", err)
	}
	return doc
}

func (d *desk) events(docID string) string {
	d.t.Helper()

	return d.text(`SELECT coalesce(string_agg(type, ' ' ORDER BY seq), '') FROM document_event WHERE document_id = $1`, docID)
}

func (d *desk) wantIntact(docID string) {
	d.t.Helper()

	report, err := d.service.VerifyChain(d.t.Context(), user1.OrgID, docID)
	if err != nil || !report.OK {
		d.t.Errorf("chain = %+v, %v, want no break", report, err)
	}
}

// wantRefusal checks the answer that a client gets for the error, and returns data.fields.
func wantRefusal(t *testing.T, err error, status int, code string) map[string]string {
	t.Helper()

	if err == nil {
		t.Fatalf("no error, want %d %s", status, code)
	}
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Get("/", func(fiber.Ctx) error { return err })
	resp, testErr := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if testErr != nil {
		t.Fatal(testErr)
	}
	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		t.Fatal(readErr)
	}
	var answer struct {
		Code string `json:"code"`
		Data struct {
			Fields map[string]string `json:"fields"`
		} `json:"data"`
	}
	if jsonErr := json.Unmarshal(raw, &answer); jsonErr != nil {
		t.Fatalf("%s: %v", raw, jsonErr)
	}
	if resp.StatusCode != status || answer.Code != code {
		t.Errorf("answer = %d %s, want %d %s", resp.StatusCode, raw, status, code)
	}
	return answer.Data.Fields
}
