package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"golang.org/x/text/encoding/charmap"

	"github.com/shurco/firmisto/internal/testutil"
)

type bulkSend struct {
	ID      string   `json:"id"`
	State   string   `json:"state"`
	Total   int      `json:"total"`
	Columns []string `json:"columns"`
	Sample  []string `json:"sample"`
	Targets []struct {
		Key string `json:"key"`
	} `json:"targets"`
	Counts struct {
		Ready     int `json:"ready"`
		Invalid   int `json:"invalid"`
		Sent      int `json:"sent"`
		Failed    int `json:"failed"`
		Cancelled int `json:"cancelled"`
	} `json:"counts"`
}

type bulkRow struct {
	Row        int      `json:"row"`
	State      string   `json:"state"`
	Data       []string `json:"data"`
	DocumentID string   `json:"document_id"`
	Errors     []struct {
		Target string `json:"target"`
		Code   string `json:"code"`
	} `json:"errors"`
}

// twoPeople is a file for newContract with the role first.
const twoPeople = "name,email,position\nAnn,ann@example.com,Designer\nBob,bob@example.com,Driver\n"

const contractColumns = `{"mapping":{"signer.first.name":0,"signer.first.email":1,"field.field-first":2}}`

func (a accessApp) uploadCSV(t *testing.T, sender auth, template, csv string, headers ...string) answer {
	t.Helper()
	body := formWith(t, "file", "people.csv", []byte(csv), map[string]string{"template_id": template})
	return a.send(t, sender, http.MethodPost, "/v1/batches", body, headers...)
}

func bulkFrom(t *testing.T, got answer, status int) bulkSend {
	t.Helper()

	var b bulkSend
	if err := json.Unmarshal(got.Data, &b); err != nil || got.status != status || b.ID == "" {
		t.Fatalf("bulk send: %d %s, want %d", got.status, got.body, status)
	}
	return b
}

// checked uploads the file and chooses the columns of contractColumns.
func (a accessApp) checked(t *testing.T, sender auth, csv string) bulkSend {
	t.Helper()

	b := bulkFrom(t, a.uploadCSV(t, sender, a.newContract(t, sender, "first"), csv), http.StatusCreated)
	return bulkFrom(t, a.send(t, sender, http.MethodPut, "/v1/batches/"+b.ID+"/mapping", contractColumns), http.StatusOK)
}

func (a accessApp) bulk(t *testing.T, sender auth, id string) bulkSend {
	t.Helper()
	return bulkFrom(t, a.send(t, sender, http.MethodGet, "/v1/batches/"+id, ""), http.StatusOK)
}

func (a accessApp) bulkRows(t *testing.T, sender auth, id, query string) ([]bulkRow, string) {
	t.Helper()

	got := a.send(t, sender, http.MethodGet, "/v1/batches/"+id+"/rows"+query, "")
	var list struct {
		Items      []bulkRow `json:"items"`
		NextCursor string    `json:"next_cursor"`
	}
	if err := json.Unmarshal(got.Data, &list); err != nil || got.status != http.StatusOK {
		t.Fatalf("rows: %d %s", got.status, got.body)
	}
	return list.Items, list.NextCursor
}

func TestBatch_ErrorsPerRow(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	org := testutil.User1.OrganizationID
	template := app.newContract(t, user, "first")
	documents := app.count(t, "document", org)

	b := bulkFrom(t, app.uploadCSV(t, user, template,
		"name,email,position\nAnn,ann@example.com,Designer\nBob,bob@example,Driver\n,carl@example.com,\n"), http.StatusCreated)
	if b.State != "draft" || b.Total != 3 || !slices.Equal(b.Columns, []string{"name", "email", "position"}) ||
		!slices.Equal(b.Sample, []string{"Ann", "ann@example.com", "Designer"}) || len(b.Targets) != 4 {
		t.Fatalf("upload: %+v", b)
	}
	app.assert(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/start", "", http.StatusServiceUnavailable, "email_not_configured")
	app.assert(t, user, http.MethodPut, "/v1/batches/"+b.ID+"/mapping", `{"mapping":{"signer.first.name":0}}`,
		http.StatusUnprocessableEntity, "fields_invalid")

	b = bulkFrom(t, app.send(t, user, http.MethodPut, "/v1/batches/"+b.ID+"/mapping", contractColumns), http.StatusOK)
	if b.State != "checked" || b.Counts.Ready != 1 || b.Counts.Invalid != 2 {
		t.Fatalf("checked: %+v", b)
	}
	rows, _ := app.bulkRows(t, user, b.ID, "?state=invalid")
	var problems []string
	for _, row := range rows {
		for _, problem := range row.Errors {
			problems = append(problems, strings.Join([]string{row.Data[1], problem.Target, problem.Code}, " "))
		}
	}
	want := []string{"bob@example signer.first.email invalid_email", "carl@example.com signer.first.name required"}
	if !slices.Equal(problems, want) || rows[0].Row != 3 || rows[1].Row != 4 {
		t.Errorf("invalid rows %+v", rows)
	}

	first, cursor := app.bulkRows(t, user, b.ID, "?limit=2")
	rest, end := app.bulkRows(t, user, b.ID, "?limit=2&cursor="+cursor)
	if len(first) != 2 || len(rest) != 1 || rest[0].Row != 4 || end != "" {
		t.Errorf("parts of the rows: %+v then %+v %q", first, rest, end)
	}
	if got := app.count(t, "document", org); got != documents {
		t.Errorf("the check made %d documents", got-documents)
	}
}

func TestBatch_ForeignOrg404(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user, other := as(t, testutil.User1, ""), as(t, testutil.AdminUser, "")
	template := app.newContract(t, user, "first")
	b := bulkFrom(t, app.uploadCSV(t, user, template, twoPeople), http.StatusCreated)

	assertAnswer(t, "a foreign template", app.uploadCSV(t, other, template, twoPeople), http.StatusNotFound, "not_found")
	for _, r := range [][3]string{
		{http.MethodGet, "", ""}, {http.MethodPut, "/mapping", contractColumns}, {http.MethodGet, "/rows", ""},
		{http.MethodPost, "/start", ""}, {http.MethodPost, "/cancel", ""}, {http.MethodGet, "/result.csv", ""},
	} {
		app.assert(t, other, r[0], "/v1/batches/"+b.ID+r[1], r[2], http.StatusNotFound, "not_found")
	}
	if got := app.send(t, other, http.MethodGet, "/v1/batches", ""); got.status != http.StatusOK || strings.Contains(got.body, b.ID) {
		t.Errorf("the list of another organization: %d %s", got.status, got.body)
	}
	if b = app.bulk(t, user, b.ID); b.State != "draft" {
		t.Errorf("after the requests of another organization: %+v", b)
	}
}

func TestBatch_List(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	template := app.newContract(t, user, "first")
	var ids []string
	for range 3 {
		ids = append(ids, bulkFrom(t, app.uploadCSV(t, user, template, twoPeople), http.StatusCreated).ID)
	}
	slices.Reverse(ids) // the newest first

	var got []string
	query := "?limit=2"
	for range 2 {
		answer := app.send(t, user, http.MethodGet, "/v1/batches"+query, "")
		var list struct {
			Items      []bulkSend `json:"items"`
			NextCursor string     `json:"next_cursor"`
		}
		if err := json.Unmarshal(answer.Data, &list); err != nil || answer.status != http.StatusOK {
			t.Fatalf("list: %d %s", answer.status, answer.body)
		}
		for _, item := range list.Items {
			got = append(got, item.ID)
		}
		query = "?limit=2&cursor=" + list.NextCursor
	}
	if !slices.Equal(got, ids) {
		t.Errorf("list %q, want %q", got, ids)
	}
	app.assert(t, user, http.MethodGet, "/v1/batches?cursor=x", "", http.StatusBadRequest, "validation_failed")
}

func TestBatch_Encoding(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	template := app.newContract(t, user, "first")
	csv, err := charmap.Windows1251.NewEncoder().String("ФИО;Почта\nАнна;anna@example.com\n")
	if err != nil {
		t.Fatal(err)
	}

	got := app.uploadCSV(t, user, template, csv)
	assertAnswer(t, "not UTF-8", got, http.StatusUnprocessableEntity, "csv_encoding")
	if !strings.Contains(got.body, "windows-1251") {
		t.Errorf("no encodings to choose from: %s", got.body)
	}
	body := formWith(t, "file", "people.csv", []byte(csv), map[string]string{"template_id": template, "encoding": "windows-1251"})
	b := bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches", body), http.StatusCreated)
	if !slices.Equal(b.Columns, []string{"ФИО", "Почта"}) || b.Sample[0] != "Анна" {
		t.Errorf("%+v", b)
	}
}

func TestBatch_Result(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	b := app.checked(t, user, "name,email,position\n=cmd,ann@example.com,+1\n")

	got := app.send(t, user, http.MethodGet, "/v1/batches/"+b.ID+"/result.csv", "")
	if got.status != http.StatusOK || got.header.Get("Content-Type") != "text/csv; charset=utf-8" ||
		!strings.Contains(got.header.Get("Content-Disposition"), "result.csv") ||
		!strings.Contains(got.body, `"'=cmd","ann@example.com","'+1","2","ready"`) {
		t.Errorf("%d %v %s", got.status, got.header, got.body)
	}
	app.assert(t, user, http.MethodGet, "/v1/batches/"+b.ID+"/result.csv?state=x", "", http.StatusBadRequest, "validation_failed")
}

func TestBatch_Idempotency(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	org := testutil.User1.OrganizationID
	template := app.newContract(t, user, "first")
	key := uuid.New().String()

	first := bulkFrom(t, app.uploadCSV(t, user, template, twoPeople, "Idempotency-Key", key), http.StatusCreated)
	second := app.uploadCSV(t, user, template, twoPeople, "Idempotency-Key", key)
	if got := bulkFrom(t, second, http.StatusCreated); got.ID != first.ID || second.header.Get("Idempotency-Replayed") != "true" {
		t.Errorf("replay %s, want %s", second.body, first.ID)
	}
	// The server has died after storing the file: the attempt after it finds the batch.
	app.running(t, key, "-1 second")
	third := app.uploadCSV(t, user, template, twoPeople, "Idempotency-Key", key)
	if got := bulkFrom(t, third, http.StatusCreated); got.ID != first.ID {
		t.Errorf("after a crash %s, want %s", third.body, first.ID)
	}
	if got := app.count(t, "batch", org); got != 1 {
		t.Errorf("%d batches, want 1", got)
	}
}
