package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

const jobsPath = "/v1/server/jobs"

// addJob stores a job with a private text in its payload and its key, and returns its id. It could run
// an hour ago.
func (a accessApp) addJob(t *testing.T, kind, status string) string {
	t.Helper()

	var id string
	err := a.pool.QueryRow(t.Context(), `
		INSERT INTO job (kind, payload, dedup_key, status, attempts, run_at, locked_until, last_error, finished_at)
		VALUES ($1, '{"email":"private@example.com"}', 'private-' || gen_random_uuid(), $2, 7, now() - interval '1 hour',
			CASE $2 WHEN 'running' THEN now() + interval '1 minute' END, 'the server answered 550',
			CASE WHEN $2 IN ('dead', 'done') THEN now() END)
		RETURNING id
	`, kind, status).Scan(&id)
	if err != nil {
		t.Fatalf("add a job: %v", err)
	}
	return id
}

type jobList struct {
	Items []map[string]any `json:"items"`
	Total int              `json:"total"`
}

func (a accessApp) listJobs(t *testing.T, query string) jobList {
	t.Helper()

	got := a.send(t, as(t, testutil.AdminUser, ""), http.MethodGet, jobsPath+query, "")
	var list jobList
	if err := json.Unmarshal(got.Data, &list); err != nil || got.status != http.StatusOK {
		t.Fatalf("GET %s: %d %s", query, got.status, got.body)
	}
	if strings.Contains(got.body, "private") {
		t.Errorf("GET %s: %s, want nothing from the payload or the key", query, got.body)
	}
	return list
}

func TestServerJobs_AdminOnly(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	retry := jobsPath + "/" + app.addJob(t, "signing.notify", "dead") + "/retry"
	before := app.data(t, "")["job"]

	for name, sender := range map[string]auth{"owner": as(t, testutil.User1, org), "key": app.asKey(t, org)} {
		for path, method := range map[string]string{jobsPath: http.MethodGet, retry: http.MethodPost} {
			if got := app.send(t, sender, method, path, ""); got.status != http.StatusForbidden {
				t.Errorf("%s: %s %s: %d %s, want 403", name, method, path, got.status, got.body)
			}
		}
	}
	app.assert(t, auth{}, http.MethodGet, jobsPath, "", http.StatusUnauthorized, "unauthorized")
	if app.data(t, "")["job"] != before {
		t.Error("a refused request changed a job")
	}
}

func TestServerJobs_NoPayload(t *testing.T) {
	app := newAccessApp(t)
	dead := []string{app.addJob(t, "signing.notify", "dead"), app.addJob(t, "webhook.deliver", "dead"), app.addJob(t, "org.invite", "dead")}
	overdue := app.addJob(t, "kind.of.another.version", "queued")
	for _, status := range []string{"done", "running"} {
		app.addJob(t, "signing.notify", status)
	}

	list := app.listJobs(t, "")
	if list.Total != 3 || len(list.Items) != 3 {
		t.Fatalf("dead jobs = %+v, want 3", list)
	}
	fields := []string{"attempts", "created_at", "finished_at", "id", "kind", "last_error", "run_at", "status"}
	if keys := slices.Sorted(maps.Keys(list.Items[0])); !slices.Equal(keys, fields) {
		t.Errorf("fields = %v, want %v", keys, fields)
	}
	if job := list.Items[0]; job["status"] != "dead" || job["attempts"] != 7.0 || job["last_error"] != "the server answered 550" {
		t.Errorf("job = %v", job)
	}

	var paged []string
	for offset := range 3 {
		page := app.listJobs(t, fmt.Sprintf("?status=dead&limit=1&offset=%d", offset))
		if page.Total != 3 || len(page.Items) != 1 {
			t.Fatalf("page %d = %+v, want one of 3", offset, page)
		}
		paged = append(paged, page.Items[0]["id"].(string))
	}
	if !slices.Equal(slices.Sorted(slices.Values(paged)), slices.Sorted(slices.Values(dead))) {
		t.Errorf("pages have %v, want %v", paged, dead)
	}
	if list := app.listJobs(t, "?limit=0&offset=9"); list.Total != 3 || list.Items == nil || len(list.Items) != 0 {
		t.Errorf("behind the end: %+v, want an empty list and the total", list)
	}

	if list := app.listJobs(t, "?status=overdue"); list.Total != 1 || list.Items[0]["id"] != overdue {
		t.Errorf("overdue jobs = %+v, want the one that no worker knows", list)
	}
	app.assert(t, as(t, testutil.AdminUser, ""), http.MethodGet, jobsPath+"?status=done", "", http.StatusBadRequest, "validation_failed")
}

func TestJobRetry_OnlyDead(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	for _, status := range []string{"queued", "running", "done"} {
		app.addJob(t, "signing.notify", status)
	}
	before := app.data(t, "")["job"]
	for _, job := range app.jobIDs(t) {
		app.assert(t, admin, http.MethodPost, jobsPath+"/"+job+"/retry", "", http.StatusConflict, "job_not_dead")
	}
	for _, missing := range []string{"00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		app.assert(t, admin, http.MethodPost, jobsPath+"/"+missing+"/retry", "", http.StatusNotFound, "not_found")
	}
	if app.data(t, "")["job"] != before {
		t.Error("a refused retry changed a job")
	}

	app.exec(t, `DELETE FROM job`)
	dead := app.addJob(t, "org.invite", "dead")
	if won := atOnce(4, func(int) int { return app.send(t, admin, http.MethodPost, jobsPath+"/"+dead+"/retry", "").status }); won != 1 {
		t.Errorf("%d of 4 retries at once worked, want 1", won)
	}
	want := job{Kind: "org.invite", Status: "queued", LastError: "the server answered 550"}
	app.assertJob(t, "retry", want)
	if ids := app.jobIDs(t); ids[0] != dead {
		t.Errorf("id = %s, want %s: a receiver recognizes the repetition by it", ids[0], dead)
	}
}

func (a accessApp) jobIDs(t *testing.T) []string {
	t.Helper()

	var ids []string
	if err := a.pool.QueryRow(t.Context(), `SELECT array_agg(id::text) FROM job`).Scan(&ids); err != nil {
		t.Fatalf("read the jobs: %v", err)
	}
	return ids
}
