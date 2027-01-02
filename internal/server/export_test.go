package server

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/export"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/appdir"
)

// finished makes a document of the office, which ann signs unless it stays open.
func (o office) finished(t *testing.T, sign bool) string {
	t.Helper()

	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""))
	if sign {
		o.signPaper(t, o.token(t, o.owner, p, 0), "ann")
	}
	return p.ID
}

func TestExport_Complete(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	mail := app.useMail(t)
	o := newOffice(t, app, "ann")
	first, second, open := o.finished(t, true), o.finished(t, true), o.finished(t, false)
	for range 2 {
		mail.Run(t) // the finished files, then the emails about them
	}

	asked := app.askExport(t, o.owner, completedOnly)
	mails := exportMails(t, mail)
	if len(mails) != 1 || mails[0].To != testutil.User1.Email {
		t.Errorf("emails about the export = %+v, want one to who has asked", mails)
	}
	e := app.export(t, o.owner, asked.ID)
	if e.State != "ready" || e.Done != 2 || e.Total != 2 {
		t.Fatalf("export = %+v, want a ready one with 2 documents", e)
	}
	content := app.download(t, o.owner, e)
	assertSums(t, content)

	pdfs := ending(content, "/signed.pdf")
	if len(pdfs) != 2 {
		t.Fatalf("finished files %v, want 2", pdfs)
	}
	for _, name := range pdfs {
		folder := strings.TrimSuffix(name, "/signed.pdf")
		id := folder[strings.LastIndex(folder, "_")+1:]
		if id != first && id != second {
			t.Errorf("%s is not a completed document", name)
		}
		file := app.send(t, o.owner, http.MethodGet, "/v1/documents/"+id+"/file", "")
		if file.body != string(content[name]) {
			t.Errorf("%s is not the finished file of the document", name)
		}
		pdfsig(t, content[name])

		var journal struct {
			Intact bool `json:"intact"`
			Events []struct {
				PrevHash string `json:"prev_hash"`
				Hash     string `json:"hash"`
				Body     string `json:"body"`
			} `json:"events"`
		}
		if err := json.Unmarshal(content[folder+"/events.json"], &journal); err != nil || !journal.Intact || len(journal.Events) == 0 {
			t.Fatalf("events.json: %v, %s", err, content[folder+"/events.json"])
		}
		for i, event := range journal.Events {
			prev, err := hex.DecodeString(event.PrevHash)
			if err != nil {
				t.Fatal(err)
			}
			if sum := sha256.Sum256(append(prev, event.Body...)); event.Hash != hex.EncodeToString(sum[:]) {
				t.Errorf("%s: the hash of event %d does not fit", folder, i+1)
			}
		}
		if !strings.Contains(string(content[folder+"/fields.json"]), "Answer of ann") {
			t.Errorf("%s: fields.json has no answer: %s", folder, content[folder+"/fields.json"])
		}
	}
	for name := range content {
		if strings.Contains(name, open) {
			t.Errorf("%s: the export has a document that is not completed", name)
		}
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(content["index.csv"]), "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Errorf("index.csv: %v, %d rows, want the header and 2", err, len(rows))
	}
	if len(ending(content, "/template.json")) == 0 || len(ending(content, "/page-001.pdf")) == 0 || content["README.txt"] == nil {
		t.Errorf("no templates or no README: %v", ending(content, ""))
	}
}

func TestExport_ForeignOrgAbsent(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann")
	mine := o.finished(t, false)
	other := as(t, testutil.User1, "")
	foreign := app.newPaper(t, other, app.newContract(t, other, "ann"), true, linkSigner("ann", ""))

	all := `{"states":["completed","sent","declined","expired","voided","draft"]}`
	asked := app.askExport(t, o.owner, all)
	app.runJobs(t)
	e := app.export(t, o.owner, asked.ID)
	content := app.download(t, o.owner, e)
	var text strings.Builder
	for name, data := range content {
		text.WriteString(name + "\n" + string(data) + "\n")
	}
	if !strings.Contains(text.String(), mine) || strings.Contains(text.String(), foreign.ID) ||
		strings.Contains(text.String(), *foreign.TemplateID) || strings.Contains(text.String(), testutil.User1.OrganizationID) {
		t.Errorf("the archive has not exactly its organization: %v", ending(content, ""))
	}

	// The one who works in the other organization finds neither the export nor its file.
	for _, path := range []string{"/v1/exports/" + e.ID, "/v1/files/" + e.FileID} {
		app.assert(t, other, http.MethodGet, path, "", http.StatusNotFound, "not_found")
	}
	app.assert(t, other, http.MethodDelete, "/v1/exports/"+e.ID, "", http.StatusNotFound, "not_found")
}

func TestExport_MemberForbidden(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	org := app.organization(t, "member")
	owner, member := as(t, testutil.User1, org), as(t, testutil.User2, org)

	e := app.askExport(t, owner, completedOnly)
	app.runJobs(t)
	e = app.export(t, owner, e.ID)
	for _, path := range []string{"/v1/exports", "/v1/exports/" + e.ID, "/v1/files/" + e.FileID} {
		app.assert(t, member, http.MethodGet, path, "", http.StatusForbidden, "forbidden")
	}
	app.assert(t, member, http.MethodPost, "/v1/exports", completedOnly, http.StatusForbidden, "forbidden")
	app.assert(t, member, http.MethodDelete, "/v1/exports/"+e.ID, "", http.StatusForbidden, "forbidden")
}

// One build at a time, the same answer to the same key, and what ends an export.
func TestExport_Lifecycle(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann")
	o.finished(t, true)
	app.runJobs(t)
	app.assert(t, o.owner, http.MethodPost, "/v1/exports", `{"states":[]}`, http.StatusUnprocessableEntity, "fields_invalid")

	first := app.askExport(t, o.owner, completedOnly, "Idempotency-Key", "one")
	if again := app.askExport(t, o.owner, completedOnly, "Idempotency-Key", "one"); again.ID != first.ID {
		t.Errorf("the same key made %s after %s", again.ID, first.ID)
	}
	app.assert(t, o.owner, http.MethodPost, "/v1/exports", completedOnly, http.StatusConflict, "export_in_progress")

	// A deleted export is not built.
	before := storedFiles(t)
	app.assert(t, o.owner, http.MethodDelete, "/v1/exports/"+first.ID, "", http.StatusOK, "")
	app.runJobs(t)
	if found := storedFiles(t); found != before {
		t.Errorf("%d files, want %d", found, before)
	}

	// A finished one goes with its file, on request or when it is old.
	for _, end := range []string{"delete", "expire"} {
		e := app.askExport(t, o.owner, completedOnly)
		app.runJobs(t)
		e = app.export(t, o.owner, e.ID)
		file := "/v1/files/" + e.FileID
		app.download(t, o.owner, e)
		if end == "delete" {
			app.assert(t, o.owner, http.MethodDelete, "/v1/exports/"+e.ID, "", http.StatusOK, "")
		} else {
			app.exec(t, `UPDATE export SET expires_at = now() WHERE id = $1`, e.ID)
			if got := app.export(t, o.owner, e.ID); got.State != "expired" || got.FileID != "" {
				t.Errorf("an old export = %+v", got)
			}
			app.assert(t, o.owner, http.MethodGet, file, "", http.StatusNotFound, "not_found")
			app.sweepExports(t)
		}
		app.assert(t, o.owner, http.MethodGet, file, "", http.StatusNotFound, "not_found")
		if found := storedFiles(t); found != before {
			t.Errorf("%s: %d files, want %d", end, found, before)
		}
	}

	// A job that is gone leaves no export that waits for ever.
	lost := app.askExport(t, o.owner, completedOnly)
	app.exec(t, `DELETE FROM job WHERE kind = 'export.build' AND status = 'queued'`)
	app.sweepExports(t)
	if got := app.export(t, o.owner, lost.ID); got.State != "failed" {
		t.Errorf("without a job = %+v", got)
	}

	// A file that is gone cannot come back: the export fails at once.
	app.exec(t, `UPDATE file SET storage_key = 'gone' WHERE kind = 'signed'`)
	damaged := app.askExport(t, o.owner, completedOnly)
	app.runJobs(t)
	if got := app.export(t, o.owner, damaged.ID); got.State != "failed" || got.Error != "file_damaged" || got.FileID != "" {
		t.Errorf("with a lost file = %+v", got)
	}
	if found := storedFiles(t); found != before {
		t.Errorf("a failed build: %d files, want %d", found, before)
	}
}

// The filter takes days in the time zone of the organization, both included.
func TestExport_Days(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann")
	id := o.finished(t, false)
	app.exec(t, `UPDATE organization SET timezone = 'Europe/Riga' WHERE id = $1`, o.org)
	app.exec(t, `UPDATE document SET created_at = '2025-12-31 23:00:00+00' WHERE id = $1`, id) // 1 January in Riga

	for _, c := range []struct {
		from, to string
		want     int
	}{
		{"2026-01-01", "2026-01-01", 1},
		{"2025-12-31", "2025-12-31", 0},
		{"2026-01-02", "", 0},
		{"", "2026-01-01", 1},
	} {
		filter, want := queries.ExportFilter{From: c.from, To: c.to, States: []string{"sent"}}, c.want
		found, err := queries.NewExportQueries(app.pool).Documents(t.Context(), o.org, filter)
		if err != nil || len(found) != want || want == 1 && found[0].Month != "2026/01" {
			t.Errorf("%+v: %+v, %v, want %d documents", filter, found, err, want)
		}
	}
}

// sweepExports does what the worker does every minute.
func (a accessApp) sweepExports(t *testing.T) {
	t.Helper()

	if err := a.exportService().Sweep(t.Context()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
}

func (a accessApp) exportService() *export.Service {
	store := files.New(a.pool, queries.NewSettingQueries(a.pool), appdir.LcFiles(), time.Now)
	return export.New(a.pool, store, signing.New(a.pool, signing.Options{AppURL: testAppURL}))
}
