package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/batch"
	"github.com/shurco/firmisto/internal/testutil"
)

func (a accessApp) startBulk(t *testing.T, sender auth, id string) bulkSend {
	t.Helper()
	return bulkFrom(t, a.send(t, sender, http.MethodPost, "/v1/batches/"+id+"/start", ""), http.StatusOK)
}

// assertBusy checks the refusal of a second bulk send, which names the one that is being sent.
func assertBusy(t *testing.T, got answer, running string) {
	t.Helper()

	var data struct {
		ID       string `json:"id"`
		FileName string `json:"file_name"`
	}
	if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusConflict || got.Code != "batch_running" {
		t.Fatalf("second start: %d %s, want 409 batch_running", got.status, got.body)
	}
	if data.ID != running || data.FileName != "people.csv" {
		t.Errorf("names %+v, want %s", data, running)
	}
}

func TestBatch_OneRunning(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user, other := as(t, testutil.User1, ""), as(t, testutil.AdminUser, "")
	first, second, third := app.checked(t, user, twoPeople), app.checked(t, user, twoPeople), app.checked(t, user, twoPeople)
	foreign := app.checked(t, other, twoPeople)
	app.startBulk(t, user, first.ID)

	assertBusy(t, app.send(t, user, http.MethodPost, "/v1/batches/"+second.ID+"/start", ""), first.ID)
	if b := app.bulk(t, user, second.ID); b.State != "checked" || b.Counts.Ready != 2 {
		t.Errorf("after the refusal: %+v", b)
	}
	app.startBulk(t, other, foreign.ID) // the limit is of one organization

	app.runJobs(t) // the first one ends by sending all
	app.startBulk(t, user, second.ID)
	assertBusy(t, app.send(t, user, http.MethodPost, "/v1/batches/"+third.ID+"/start", ""), second.ID)

	bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches/"+second.ID+"/cancel", ""), http.StatusOK)
	app.startBulk(t, user, third.ID)
}

// A start that has not committed yet counts: the second one waits for it and is refused.
func TestBatch_StartAtOnce(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	first, second := app.checked(t, user, twoPeople), app.checked(t, user, twoPeople)

	tx, err := app.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `UPDATE batch SET state = 'running' WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	started := make(chan answer, 1)
	go func() { started <- app.send(t, user, http.MethodPost, "/v1/batches/"+second.ID+"/start", "") }()

	select {
	case got := <-started:
		t.Fatalf("the second start did not wait: %d %s", got.status, got.body)
	case <-time.After(500 * time.Millisecond):
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertBusy(t, <-started, first.ID)
}

// age moves what the erasure counts from into the past.
func (a accessApp) age(t *testing.T, id, column string, days int) {
	t.Helper()
	a.exec(t, `UPDATE batch SET `+column+` = now() - make_interval(days => $2) WHERE id = $1`, id, days)
}

func (a accessApp) purge(t *testing.T) {
	t.Helper()
	if err := batch.Purge(t.Context(), a.pool); err != nil {
		t.Fatalf("purge: %v", err)
	}
}

// kept tells how many rows of a bulk send still have their cells or errors.
func (a accessApp) kept(t *testing.T, id string) (n int) {
	t.Helper()

	err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM batch_row WHERE batch_id = $1 AND (data <> '[]' OR errors <> '[]')`, id).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

const oneWrong = twoPeople + ",carl@example.com,Cook\n"

func TestBatch_Erase(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	upload := func() bulkSend {
		return bulkFrom(t, app.uploadCSV(t, user, app.newContract(t, user, "first"), oneWrong), http.StatusCreated)
	}

	done := app.checked(t, user, oneWrong)
	app.startBulk(t, user, done.ID)
	app.runJobs(t)
	cancelled := app.checked(t, user, oneWrong)
	app.startBulk(t, user, cancelled.ID)
	bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches/"+cancelled.ID+"/cancel", ""), http.StatusOK)
	running := app.checked(t, user, oneWrong)
	app.startBulk(t, user, running.ID)
	checked, draft := app.checked(t, user, oneWrong), upload()

	app.purge(t) // marks the end of the one that has sent all
	app.age(t, done.ID, "ended_at", 29)
	app.age(t, cancelled.ID, "ended_at", 29)
	app.age(t, checked.ID, "created_at", 29)
	app.age(t, draft.ID, "created_at", 29)
	app.age(t, running.ID, "created_at", 400)
	app.purge(t)
	for _, id := range []string{done.ID, cancelled.ID, running.ID, checked.ID, draft.ID} {
		if app.kept(t, id) == 0 {
			t.Fatalf("%s is erased too early", id)
		}
	}

	app.age(t, done.ID, "ended_at", 31)
	app.age(t, cancelled.ID, "ended_at", 31)
	app.age(t, checked.ID, "created_at", 31)
	app.age(t, draft.ID, "created_at", 31)
	app.purge(t)

	if app.kept(t, running.ID) == 0 {
		t.Error("a running bulk send is erased")
	}
	for _, id := range []string{done.ID, cancelled.ID, checked.ID, draft.ID} {
		if n := app.kept(t, id); n != 0 {
			t.Errorf("%s keeps the data of %d rows", id, n)
		}
		got := app.send(t, user, http.MethodGet, "/v1/batches/"+id, "")
		if strings.Contains(got.body, "ann@example.com") || strings.Contains(got.body, `"data_erased_at":null`) {
			t.Errorf("after the erasure: %s", got.body)
		}
		if b := bulkFrom(t, got, http.StatusOK); b.Total != 3 || len(b.Columns) != 0 || len(b.Sample) != 0 {
			t.Errorf("%+v", b)
		}
	}

	// The counts and the documents stay, the data does not.
	if b := app.bulk(t, user, done.ID); b.State != "done" || b.Counts.Sent != 2 || b.Counts.Invalid != 1 {
		t.Errorf("%+v", b)
	}
	rows, _ := app.bulkRows(t, user, done.ID, "")
	if len(rows) != 3 || rows[0].DocumentID == "" || slices.ContainsFunc(rows, func(r bulkRow) bool { return len(r.Data)+len(r.Errors) > 0 }) {
		t.Errorf("rows %+v", rows)
	}
	result := app.send(t, user, http.MethodGet, "/v1/batches/"+done.ID+"/result.csv", "")
	if result.status != http.StatusOK || strings.Contains(result.body, "Ann") || !strings.Contains(result.body, `"2","sent","`+rows[0].DocumentID+`",""`) {
		t.Errorf("result.csv: %d %s", result.status, result.body)
	}

	// What was never sent cannot be sent any more.
	app.assert(t, user, http.MethodPost, "/v1/batches/"+checked.ID+"/start", "", http.StatusConflict, "batch_erased")
	app.assert(t, user, http.MethodPut, "/v1/batches/"+checked.ID+"/mapping", contractColumns, http.StatusConflict, "batch_erased")
	app.assert(t, user, http.MethodPut, "/v1/batches/"+draft.ID+"/mapping", contractColumns, http.StatusConflict, "batch_erased")
	app.assert(t, user, http.MethodPost, "/v1/batches/"+draft.ID+"/cancel", "", http.StatusConflict, "batch_erased")
}

// A row whose job died without marking it must not keep the bulk send running for good.
func TestBatch_LostJob(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	lost := app.checked(t, user, twoPeople)
	app.startBulk(t, user, lost.ID)
	next := app.checked(t, user, twoPeople)

	app.purge(t) // the jobs still wait
	if b := app.bulk(t, user, lost.ID); b.State != "running" || b.Counts.Ready != 2 {
		t.Fatalf("with its jobs: %+v", b)
	}

	app.exec(t, `UPDATE job SET status = 'dead', finished_at = now() WHERE kind = 'batch.row'`)
	app.purge(t)
	if b := app.bulk(t, user, lost.ID); b.State != "done" || b.Counts.Failed != 2 {
		t.Errorf("without its jobs: %+v, want two failed rows and the end", b)
	}
	app.startBulk(t, user, next.ID)
}
