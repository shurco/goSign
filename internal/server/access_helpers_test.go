package server

import (
	"cmp"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/testutil"
)

// accessApp is the app of the server with its database, and who sends the requests.
type accessApp struct {
	*fiber.App
	pool *pgxpool.Pool
}

func newAccessApp(t *testing.T) accessApp {
	t.Helper()

	d := testDeps(t)
	return accessApp{App: newApp(d), pool: d.pool}
}

// auth is a header that identifies the sender of a request.
type auth struct{ name, value string }

// as returns a token of the user in the organization; an empty orgID gives the one the user
// opens after signing in.
func as(t *testing.T, user testutil.FixtureUser, orgID string) auth {
	t.Helper()

	token, _, err := middleware.NewToken(middleware.TokenAccess, user.ID, cmp.Or(orgID, user.AccountID), 1)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	return auth{"Authorization", "Bearer " + token}
}

func (a accessApp) asKey(t *testing.T, orgID string) auth {
	t.Helper()

	key, _, err := services.NewAPIKeyService(queries.NewAPIKeyRepository(a.pool)).CreateAPIKey(t.Context(), orgID, "test", nil)
	if err != nil {
		t.Fatalf("create api key: %v", err)
	}
	return auth{"X-API-Key", key}
}

type answer struct {
	status int
	body   string
	Code   string          `json:"code"`
	Data   json.RawMessage `json:"data"`
}

func (a accessApp) send(t *testing.T, sender auth, method, path, body string, headers ...string) answer {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if sender.name != "" {
		req.Header.Set(sender.name, sender.value)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := a.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	got := answer{status: resp.StatusCode, body: string(raw)}
	_ = json.Unmarshal(raw, &got) // not every answer is JSON
	return got
}

func (a accessApp) assert(t *testing.T, sender auth, method, path, body string, wantStatus int, wantCode string) {
	t.Helper()

	if got := a.send(t, sender, method, path, body); got.status != wantStatus || got.Code != wantCode {
		t.Errorf("%s %s: %d %s, want %d %q", method, path, got.status, got.body, wantStatus, wantCode)
	}
}

// organization creates an organization of User1 where User2 has the role.
func (a accessApp) organization(t *testing.T, role models.OrganizationRole) string {
	t.Helper()

	q := queries.NewOrganizationQueries(a.pool)
	org := &models.Organization{ID: uuid.NewString(), Name: "Acme"}
	if err := q.CreateOrganization(t.Context(), org, testutil.User1.ID); err != nil {
		t.Fatalf("create organization: %v", err)
	}
	err := q.AddOrganizationMember(t.Context(), &models.OrganizationMember{
		ID: uuid.NewString(), OrganizationID: org.ID, UserID: testutil.User2.ID, Role: role,
	})
	if err != nil {
		t.Fatalf("add member: %v", err)
	}
	return org.ID
}

func (a accessApp) exec(t *testing.T, sql string, args ...any) {
	t.Helper()

	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("exec: %v", err)
	}
}
