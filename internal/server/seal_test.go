package server

import (
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/internal/testutil/mailbox"
	"github.com/shurco/gosign/pkg/appdir"
)

// signedOffice is an office with a document that ann has signed, and her token.
func signedOffice(t *testing.T) (o office, p paper, ann string) {
	t.Helper()

	useDataDir(t)
	o = newOffice(t, newAccessApp(t), "ann")
	p = o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""))
	ann = o.token(t, o.owner, p, 0)
	o.signPaper(t, ann, "ann")
	return o, p, ann
}

// runTogether runs the jobs of two workers and lets both come to the end of their work before one of
// them can store its file.
func (a accessApp) runTogether(t *testing.T, docID string) {
	t.Helper()

	mailbox.Register(t, a.pool)
	var workers sync.WaitGroup
	defer workers.Wait() // the rollback below comes first and lets them go
	tx, err := a.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := tx.Exec(t.Context(), `SELECT 1 FROM document WHERE id = $1 FOR UPDATE`, docID); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		workers.Go(func() { jobs.RunDue(t.Context(), a.pool, time.Now()) })
	}
	waiting := 0
	for deadline := time.Now().Add(time.Minute); waiting < 2 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		err := a.pool.QueryRow(t.Context(), `
			SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
		`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
	}
	if waiting < 2 {
		t.Errorf("%d workers wait for the document, want 2", waiting)
	}
}

// Two jobs and twenty readers: there is one file, and everybody gets it.
func TestSeal_OneFile(t *testing.T) {
	o, p, ann := signedOffice(t)
	path := "/v1/documents/" + p.ID
	assertAnswer(t, "again", o.send(t, o.owner, http.MethodPost, path+"/seal", ""), http.StatusAccepted, "")
	// The request makes no second job while the first one waits.
	if err := jobs.Enqueue(t.Context(), o.pool, jobs.KindDocumentSeal, jobs.DocumentSeal{DocumentID: p.ID}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if o.paper(t, o.owner, p.ID).Sealed {
		t.Error("the document is sealed before the worker has run")
	}
	before := storedFiles(t)
	o.runTogether(t, p.ID)

	sums := make([][sha256.Size]byte, 20)
	if got := atOnce(len(sums), func(i int) int {
		file := o.send(t, o.viewer, http.MethodGet, path+"/file", "")
		if i%2 == 1 {
			file = o.signer(t, ann, http.MethodGet, "/file", "")
		}
		sums[i] = sha256.Sum256([]byte(file.body))
		return file.status
	}); int(got) != len(sums) {
		t.Fatalf("%d downloads, want %d", got, len(sums))
	}
	for i, sum := range sums {
		if sum != sums[0] {
			t.Errorf("download %d has the hash %x, want %x", i, sum, sums[0])
		}
	}

	var events int
	var sum []byte
	err := o.pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM document_event WHERE document_id = d.id AND type = 'document.sealed'), f.sha256
		FROM document d JOIN file f ON f.id = d.file_id WHERE d.id = $1
	`, p.ID).Scan(&events, &sum)
	if err != nil || events != 1 || string(sum) != string(sums[0][:]) {
		t.Errorf("%d events, the hash %x, %v, want one event and the hash of the downloads", events, sum, err)
	}
	o.assertFinishedFiles(t, 1)
	if found := storedFiles(t); found != before+1 {
		t.Errorf("%d files on the disk, want %d: the slower worker deletes its file", found, before+1)
	}
	if !o.paper(t, o.owner, p.ID).Sealed {
		t.Error("the document is not sealed")
	}
	o.assert(t, o.owner, http.MethodPost, path+"/seal", "", http.StatusConflict, "completed")
	o.assert(t, o.viewer, http.MethodPost, path+"/seal", "", http.StatusForbidden, "forbidden")
}

// storedFiles counts the files in the local storage. Its folder is made with the first file.
func storedFiles(t *testing.T) (found int) {
	t.Helper()

	err := filepath.WalkDir(appdir.LcFiles(), func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			found++
		}
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestFile_NotReady(t *testing.T) {
	o, p, ann := signedOffice(t)
	routes := map[string]auth{
		"/v1/documents/" + p.ID + "/file":         o.viewer,
		"/v1/signing-links/" + p.ID + "/document": o.key,
		"/v1/sign/" + ann + "/file":               {},
		"/v1/public/sign/" + ann + "/document":    {},
	}
	for path, sender := range routes {
		got := o.send(t, sender, http.MethodGet, path, "")
		assertAnswer(t, path, got, http.StatusConflict, "file_not_ready")
		if !strings.Contains(got.body, "The file is being prepared. Try again in a moment") {
			t.Errorf("%s: %s, want that the file will come", path, got.body)
		}
	}

	// The worker has given up: nobody should wait for the file.
	o.exec(t, `UPDATE job SET status = 'dead', run_at = now() - interval '1 minute' WHERE kind = $1`, jobs.KindDocumentSeal)
	if err := signing.New(o.pool, signing.Options{}).MarkLostFiles(t.Context(), "failed"); err != nil {
		t.Fatal(err)
	}
	for path, sender := range routes {
		assertAnswer(t, path, o.send(t, sender, http.MethodGet, path, ""), http.StatusConflict, "seal_failed")
	}
	o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+p.ID+"/seal", "", http.StatusAccepted, "")
	assertAnswer(t, "asked again", o.send(t, o.viewer, http.MethodGet, "/v1/documents/"+p.ID+"/file", ""), http.StatusConflict, "file_not_ready")

	o.exec(t, `UPDATE document SET title = 'Sale 1/2' WHERE id = $1`, p.ID)
	o.runJobs(t)
	for path, sender := range routes {
		got := o.send(t, sender, http.MethodGet, path, "")
		assertQR(t, path, got, p.ID)
		if name := got.header.Get("Content-Disposition"); name != `attachment; filename="Sale 1_2.pdf"` {
			t.Errorf("%s: %s, want the title as the name", path, name)
		}
		// The middleware would pack it again, with a second copy in memory. A link of a signer also says no-store.
		if cache := got.header.Get("Cache-Control"); !strings.HasSuffix(cache, "no-transform") || strings.Contains(path, "/sign/") != strings.Contains(cache, "no-store") {
			t.Errorf("%s: Cache-Control %q", path, cache)
		}
	}
}

// Who had the place of a signer before must not get the document of the others.
func TestFile_ReplacedSigner(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "ann@example.com"))
	old := o.token(t, o.owner, p, 0)
	o.assert(t, o.owner, http.MethodPatch, "/v1/documents/"+p.ID+"/signers/"+p.Signers[0].ID, `{"name":"Eve","email":"eve@example.com"}`, http.StatusOK, "")
	eve := o.token(t, o.owner, p, 0)
	o.signPaper(t, eve, "ann")
	o.runJobs(t)

	o.assertSigner(t, "replaced", old, http.MethodGet, "/file", "", http.StatusNotFound, "not_found")
	o.assert(t, auth{}, http.MethodGet, "/v1/public/sign/"+old+"/document", "", http.StatusNotFound, "not_found")
	assertQR(t, "eve", o.signer(t, eve, http.MethodGet, "/file", ""), p.ID)
	o.assert(t, as(t, testutil.User2, ""), http.MethodGet, "/v1/documents/"+p.ID+"/file", "", http.StatusNotFound, "not_found")
}
