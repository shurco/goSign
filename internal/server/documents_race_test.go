package server

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/firmisto/internal/testutil"
)

// A request without files takes no lock on the id. If it makes the document while the pages of another
// request are being stored, that one answers with it and leaves no file behind.
func TestCreateDocument_SameIDWithoutFiles(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	template, id := app.newSignable(t, user), uuid.NewString()
	count := func() (rows int) {
		t.Helper()
		if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM file`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	rows, files := count(), storedFiles(t)

	// The lock stops the request with the files at its first row, after it has found the id free. It lets
	// the other one pass: a new document locks the rows of "file" that it may refer to.
	var first, second answer
	var running sync.WaitGroup
	defer running.Wait() // the rollback below comes first and lets it go
	tx, err := app.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := tx.Exec(t.Context(), `LOCK TABLE file IN SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	running.Go(func() {
		first = app.send(t, user, http.MethodPost, "/v1/documents", fileBody(`"id":"`+id+`","name":"From files"`, sheet(1)))
	})
	waiting := 0
	for deadline := time.Now().Add(time.Minute); waiting == 0 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		err := app.pool.QueryRow(t.Context(), `
			SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
		`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
	}
	if waiting == 0 {
		t.Fatal("the request with the files does not wait")
	}

	second = app.send(t, user, http.MethodPost, "/v1/documents",
		`{"id":"`+id+`","template_id":"`+template+`","title":"From template","signers":[`+linkSigner("first", "")+`]}`)
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	running.Wait()

	for name, got := range map[string]answer{"with files": first, "without": second} {
		if doc := paperFrom(t, got, http.StatusCreated); doc.ID != id || doc.Title != "From template" {
			t.Errorf("%s: %+v, want the document of the template", name, doc)
		}
	}
	if again, disk := count(), storedFiles(t); again != rows || disk != files {
		t.Errorf("%d rows and %d files, want %d and %d", again, disk, rows, files)
	}
}
