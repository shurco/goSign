package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

type jobsHealth struct {
	OldestOverdueSeconds int `json:"oldest_overdue_seconds"`
	Dead                 int `json:"dead"`
}

func getJobsHealth(t *testing.T, pool *pgxpool.Pool) *jobsHealth {
	t.Helper()

	app := fiber.New()
	app.Get("/health", NewHealthHandler(nil, queries.NewJobQueries(pool)).Health)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/health", nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	var answer struct {
		Data struct {
			Jobs *jobsHealth `json:"jobs"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Fatalf("parse %s: %v", body, err)
	}
	return answer.Data.Jobs
}

func TestHealth_Jobs(t *testing.T) {
	const hour = 3600
	pool := testutil.NewTestDB(t)

	// Each step adds a job: run_at and locked_until are relative to now.
	for _, tt := range []struct {
		name, status       string
		runAt, lockedUntil time.Duration
		age, dead          int
	}{
		{"due later", "queued", time.Hour, 0, 0, 0},
		{"running", "running", -9 * time.Hour, time.Hour, 0, 0},
		{"done", "done", -9 * time.Hour, 0, 0, 0},
		{"dead", "dead", -9 * time.Hour, 0, 0, 1},
		{"its worker disappeared", "running", -9 * time.Hour, -time.Hour, hour, 1},
		{"overdue", "queued", -2 * time.Hour, 0, 2 * hour, 1},
	} {
		_, err := pool.Exec(t.Context(),
			`INSERT INTO job (kind, payload, status, run_at, locked_until) VALUES ('test', '{}', $1, $2, $3)`,
			tt.status, time.Now().Add(tt.runAt), time.Now().Add(tt.lockedUntil))
		if err != nil {
			t.Fatalf("%s: insert: %v", tt.name, err)
		}
		got := getJobsHealth(t, pool)
		if got == nil {
			t.Fatalf("%s: no jobs in the answer", tt.name)
		}
		if got.Dead != tt.dead || got.OldestOverdueSeconds < tt.age || got.OldestOverdueSeconds > tt.age+60 {
			t.Errorf("%s: got %+v, want age %d and %d dead", tt.name, *got, tt.age, tt.dead)
		}
	}
}

// The API is alive without its database, but it cannot tell about the jobs.
func TestHealth_NoDatabase(t *testing.T) {
	pool := testutil.NewTestDB(t)
	pool.Close()

	if got := getJobsHealth(t, pool); got != nil {
		t.Errorf("jobs = %+v, want none", *got)
	}
}
