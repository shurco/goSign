package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

func jobsHealth(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()

	app := fiber.New()
	app.Get("/health", NewHealthHandler(nil, queries.NewJobQueries(pool)).Health)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/health", nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	var answer struct {
		Data struct {
			Jobs string `json:"jobs"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&answer); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("health: %d, %v, want 200", resp.StatusCode, err)
	}
	return answer.Data.Jobs
}

// A dead job changes nothing: the page is public, and it would show that somebody has an account.
func TestHealth_Jobs(t *testing.T) {
	pool := testutil.NewTestDB(t)
	health := func() (got string) {
		for range 20 { // the handler gives the database half a second, and other tests keep it busy
			if got = jobsHealth(t, pool); got != "unavailable" {
				break
			}
		}
		return got
	}

	// Each step adds a job: run_at and locked_until are relative to now.
	for _, tt := range []struct {
		name, status       string
		runAt, lockedUntil time.Duration
		want               string
	}{
		{"due later", "queued", time.Hour, 0, "ok"},
		{"due now", "queued", 0, 0, "ok"},
		{"running", "running", -9 * time.Hour, time.Hour, "ok"},
		{"done", "done", -9 * time.Hour, 0, "ok"},
		{"dead", "dead", -9 * time.Hour, 0, "ok"},
		{"its worker disappeared", "running", -9 * time.Hour, -time.Hour, "delayed"},
	} {
		_, err := pool.Exec(t.Context(),
			`INSERT INTO job (kind, payload, status, run_at, locked_until) VALUES ('test', '{}', $1, $2, $3)`,
			tt.status, time.Now().Add(tt.runAt), time.Now().Add(tt.lockedUntil))
		if err != nil {
			t.Fatalf("%s: insert: %v", tt.name, err)
		}
		if got := health(); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}

	if _, err := pool.Exec(t.Context(), `DELETE FROM job WHERE status = 'running'`); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE job SET run_at = now() - interval '2 minutes' WHERE status = 'queued'`); err != nil {
		t.Fatalf("move: %v", err)
	}
	if got := health(); got != "delayed" {
		t.Errorf("overdue: %q, want delayed", got)
	}
}

// The API is alive without its database, but it cannot tell about the jobs.
func TestHealth_NoDatabase(t *testing.T) {
	pool := testutil.NewTestDB(t)
	pool.Close()

	if got := jobsHealth(t, pool); got != "unavailable" {
		t.Errorf("jobs = %q, want unavailable", got)
	}
}
