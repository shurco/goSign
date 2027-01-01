package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/appdir"
)

// buildExport asks for an export, builds it and returns it as GET /v1/exports/{id} shows it.
func (a accessApp) buildExport(t *testing.T, sender auth, body string) exported {
	t.Helper()

	asked := a.askExport(t, sender, body)
	a.runJobs(t)
	return a.export(t, sender, asked.ID)
}

// A browser follows the signed address without a sign-in, and the state of the export still counts.
func TestExport_SignedAddress(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann")
	o.finished(t, true)
	app.runJobs(t)
	anonymous := auth{}

	e := app.buildExport(t, o.owner, completedOnly)
	if !strings.HasPrefix(e.URL, "/v1/files/"+e.FileID+"?exp=") {
		t.Fatalf("url = %q", e.URL)
	}
	// Only the answer about one export has it.
	if list := app.send(t, o.owner, http.MethodGet, "/v1/exports", ""); strings.Contains(list.body, "sig=") {
		t.Errorf("the list gives signed addresses: %s", list.body)
	}

	got := app.send(t, anonymous, http.MethodGet, e.URL, "", "Accept-Encoding", "gzip")
	header := got.header
	if got.status != http.StatusOK || header.Get("Content-Type") != "application/zip" || int64(len(got.body)) != e.Size ||
		!strings.HasPrefix(header.Get("Content-Disposition"), "attachment;") || header.Get("Cache-Control") != "private, no-store" {
		t.Errorf("signed download: %d, %d bytes, %v", got.status, len(got.body), header)
	}
	if header.Get("ETag") != "" || header.Get("Content-Encoding") != "" {
		t.Errorf("the archive went through etag or compress: %v", header)
	}

	// Without the signature there is no way in, and it opens nothing else.
	app.assert(t, anonymous, http.MethodGet, "/v1/files/"+e.FileID, "", http.StatusUnauthorized, "unauthorized")
	for _, path := range []string{e.URL + "x", e.URL + "&variant=preview", strings.Replace(e.URL, "exp=", "exp=9", 1)} {
		app.assert(t, anonymous, http.MethodGet, path, "", http.StatusNotFound, "not_found")
	}

	// A signature is of one file only.
	second := app.buildExport(t, o.owner, completedOnly)
	swapped := strings.Replace(e.URL, e.FileID, second.FileID, 1)
	app.assert(t, anonymous, http.MethodGet, swapped, "", http.StatusNotFound, "not_found")

	app.exec(t, `UPDATE export SET expires_at = now() WHERE id = $1`, e.ID)
	app.assert(t, anonymous, http.MethodGet, e.URL, "", http.StatusNotFound, "not_found")
	if got := app.export(t, o.owner, e.ID); got.URL != "" {
		t.Errorf("an expired export has the url %q", got.URL)
	}

	deleted := app.buildExport(t, o.owner, completedOnly)
	app.assert(t, o.owner, http.MethodDelete, "/v1/exports/"+deleted.ID, "", http.StatusOK, "")
	app.assert(t, anonymous, http.MethodGet, deleted.URL, "", http.StatusNotFound, "not_found")
}

// A document without a finished file has its pages, and nothing that its signer has not signed.
func TestExport_Unfinished(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann")
	done := o.finished(t, true)
	app.runJobs(t)
	sent := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""))
	token := o.token(t, o.owner, sent, 0)
	service := signing.New(app.pool, signing.Options{AppURL: testAppURL})
	if err := service.SaveDraft(t.Context(), token, map[string]any{"field-ann": "Half typed secret"}); err != nil {
		t.Fatalf("save the draft: %v", err)
	}
	draft := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", ""))
	app.exec(t, `UPDATE template SET archived_at = now() WHERE id = $1`, o.template)

	content := app.download(t, o.owner, app.buildExport(t, o.owner, `{"states":["completed","sent","draft"]}`))
	assertSums(t, content)
	pages := strings.Join(ending(content, "/page-001.pdf"), "\n")
	for _, id := range []string{sent.ID, draft.ID} {
		if !strings.Contains(pages, id+"/page-001.pdf") {
			t.Errorf("no pages of %s: %s", id, pages)
		}
	}
	if strings.Contains(pages, done) {
		t.Errorf("a finished document has pages besides its file: %s", pages)
	}
	for name, data := range content {
		for _, secret := range []string{"Half typed secret", token, "/s/"} {
			if name != "README.txt" && !strings.HasSuffix(name, ".pdf") && strings.Contains(string(data), secret) {
				t.Errorf("%s holds %q", name, secret)
			}
		}
	}
}

func TestExport_Limit(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann")

	var ready []exported
	for range 3 {
		ready = append(ready, app.buildExport(t, o.owner, completedOnly))
	}
	before := storedFiles(t)
	app.assert(t, o.owner, http.MethodPost, "/v1/exports", completedOnly, http.StatusConflict, "export_limit")
	for _, e := range ready { // nothing goes by itself
		if got := app.export(t, o.owner, e.ID); got.State != "ready" {
			t.Errorf("after the refusal: %+v", got)
		}
	}
	if found := storedFiles(t); found != before {
		t.Errorf("%d files, want %d", found, before)
	}

	// One that has expired makes room, also before the sweep, and so does a deleted one.
	app.exec(t, `UPDATE export SET expires_at = now() WHERE id = $1`, ready[0].ID)
	app.buildExport(t, o.owner, completedOnly)
	app.assert(t, o.owner, http.MethodPost, "/v1/exports", completedOnly, http.StatusConflict, "export_limit")
	app.assert(t, o.owner, http.MethodDelete, "/v1/exports/"+ready[1].ID, "", http.StatusOK, "")
	app.askExport(t, o.owner, completedOnly)
}

// An archive whose bytes cannot be removed keeps its rows, so that it is tried again.
func TestExport_RemovalTriedAgain(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root removes from a read-only folder")
	}
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann")
	e := app.buildExport(t, o.owner, completedOnly)

	var key string
	if err := app.pool.QueryRow(t.Context(), `SELECT storage_key FROM file WHERE id = $1`, e.FileID).Scan(&key); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Dir(filepath.Join(appdir.LcFiles(), key))
	lock := func(mode os.FileMode) {
		if err := os.Chmod(folder, mode); err != nil {
			t.Fatal(err)
		}
	}
	lock(0o500)
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	rows := func() (n int) {
		if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM export e JOIN file f ON f.id = e.file_id`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if got := app.send(t, o.owner, http.MethodDelete, "/v1/exports/"+e.ID, ""); got.status != http.StatusInternalServerError || rows() != 1 {
		t.Errorf("delete: %d, %d rows, want 500 and the rows", got.status, rows())
	}
	app.exec(t, `UPDATE export SET expires_at = now() WHERE id = $1`, e.ID)
	if err := app.exportService().Sweep(t.Context()); err == nil || rows() != 1 {
		t.Errorf("sweep: %v, %d rows, want an error and the rows", err, rows())
	}
	lock(0o700)
	app.sweepExports(t)
	if _, err := os.Stat(filepath.Join(appdir.LcFiles(), key)); !os.IsNotExist(err) || rows() != 0 {
		t.Errorf("after the sweep: %v, %d rows", err, rows())
	}
}
