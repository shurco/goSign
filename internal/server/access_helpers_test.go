package server

import (
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/services"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
)

// accessApp is the app of the server with its database, and who sends the requests.
type accessApp struct {
	*fiber.App
	pool *pgxpool.Pool
}

// newAccessApp keeps its files in a temporary folder, the one of useDataDir if the test has called it.
func newAccessApp(t *testing.T) accessApp {
	t.Helper()

	if os.Getenv("FIRMISTO_DATA_DIR") == "" {
		useDataDir(t)
	}

	d := testDeps(t)
	return accessApp{App: newApp(d), pool: d.pool}
}

// auth is a header that identifies the sender of a request.
type auth struct{ name, value string }

// as returns a token of the user in the organization; an empty orgID gives the one the user
// opens after signing in. The token is of the session that has the id of the user, which the test
// database and a stand have.
func as(t *testing.T, user testutil.FixtureUser, orgID string) auth {
	t.Helper()

	token, _, err := middleware.NewToken(middleware.TokenAccess, user.ID, cmp.Or(orgID, user.OrganizationID), user.ID)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	return auth{"Authorization", "Bearer " + token}
}

func (a accessApp) asKey(t *testing.T, orgID string) auth {
	t.Helper()

	key, _, err := services.NewAPIKeyService(queries.NewAPIKeyRepository(a.pool)).CreateAPIKey(t.Context(), orgID, "test", models.OrganizationRoleAdmin, nil)
	if err != nil {
		t.Fatalf("create api key: %v", err)
	}
	return auth{"X-API-Key", key}
}

// contentType knows the forms of keyForm. JSON never begins so.
func contentType(body string) string {
	if strings.HasPrefix(body, "--"+formBoundary) {
		return "multipart/form-data; boundary=" + formBoundary
	}
	return "application/json"
}

type answer struct {
	status int
	header http.Header
	body   string
	Code   string          `json:"code"`
	Data   json.RawMessage `json:"data"`
}

func (a accessApp) send(t *testing.T, sender auth, method, path, body string, headers ...string) answer {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.URL.Opaque, _, _ = strings.Cut(path, "?") // sends the bytes of the path as they are
	req.Header.Set("Content-Type", contentType(body))
	if sender.name != "" {
		req.Header.Set(sender.name, sender.value)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
		if headers[i] == "Host" {
			req.Host = headers[i+1]
		}
	}
	resp, err := a.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	got := answer{status: resp.StatusCode, header: resp.Header, body: string(raw)}
	_ = json.Unmarshal(raw, &got) // not every answer is JSON
	return got
}

func (a accessApp) assert(t *testing.T, sender auth, method, path, body string, wantStatus int, wantCode string) {
	t.Helper()

	if got := a.send(t, sender, method, path, body); got.status != wantStatus || got.Code != wantCode {
		t.Errorf("%s %s: %d %s, want %d %q", method, path, got.status, got.body, wantStatus, wantCode)
	}
}

// useMail gives the app a mail server and runs its jobs when the test asks for the emails.
func (a accessApp) useMail(t *testing.T) *mailbox.Mailbox {
	t.Helper()
	return mailbox.Use(t, a.pool, nil)
}

// runJobs runs the jobs that are due, for a test without a mail server. After the last signature this
// makes the finished file, and the emails about it are due in the next run.
func (a accessApp) runJobs(t *testing.T) {
	t.Helper()
	mailbox.Register(t, a.pool)
	jobs.RunDue(t.Context(), a.pool, time.Now())
}

// organization creates an organization of User1 where User2 has the role.
func (a accessApp) organization(t *testing.T, role models.OrganizationRole) string {
	t.Helper()

	q := queries.NewOrganizationQueries(a.pool)
	org := &models.Organization{ID: uuid.NewString(), Name: "Acme"}
	if err := q.CreateOrganization(t.Context(), org, testutil.User1.ID); err != nil {
		t.Fatalf("create organization: %v", err)
	}
	a.addMember(t, org.ID, testutil.User2.ID, role)
	return org.ID
}

func (a accessApp) exec(t *testing.T, sql string, args ...any) {
	t.Helper()

	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("exec: %v", err)
	}
}
