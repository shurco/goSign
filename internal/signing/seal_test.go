package signing

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const signedFiles = `SELECT count(*)::text FROM file WHERE kind = 'signed'`

// publish gives the document a file as the worker does, only without bytes.
func (d *desk) publish(docID string) (published bool, err error) {
	d.t.Helper()

	sum := sha256.Sum256([]byte("finished"))
	return d.service.Publish(d.t.Context(), docID, Sealed{SHA256: hexSum("finished"), Fingerprint: "a certificate", Level: "B-B"},
		func(ctx context.Context, q queries.Querier) (string, error) {
			id := uuid.NewV4().String()
			return id, queries.NewFileQueries(q).AddFile(ctx, user1.OrgID, queries.File{
				ID: id, Kind: files.KindSigned, Backend: "local", Key: id, SHA256: sum[:], Size: 8, MIME: "application/pdf",
			})
		})
}

func (d *desk) seal(docID string) {
	d.t.Helper()

	if published, err := d.publish(docID); err != nil || !published {
		d.t.Fatalf("publish = %t, %v", published, err)
	}
}

// signed is a completed document of ann.
func (d *desk) signed() *Document {
	d.t.Helper()

	doc := d.sent("ann")
	ok(d.t, d.complete(doc, "ann", "Ann"))
	return d.load(doc.ID)
}

func (d *desk) sealJobs() string {
	d.t.Helper()

	return d.text(`SELECT coalesce(string_agg(payload->>'document_id', ' '), '') FROM job WHERE kind = $1`, jobs.KindDocumentSeal)
}

func TestPublish_Once(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.signed()
	if got := d.sealJobs(); got != doc.ID {
		t.Errorf("jobs for %q, want one for the completed document", got)
	}
	d.seal(doc.ID)
	first := d.load(doc.ID)
	if first.FileID == "" || first.Status != DocumentCompleted || !first.FinishedAt.Equal(*doc.FinishedAt) {
		t.Errorf("document = %+v, want the file and no other change", first)
	}

	if published, err := d.publish(doc.ID); err != nil || published {
		t.Errorf("second file: published = %t, %v", published, err)
	}
	if got := d.load(doc.ID).FileID; got != first.FileID {
		t.Errorf("file = %s, want the first one %s", got, first.FileID)
	}
	if got := d.text(signedFiles); got != "1" {
		t.Errorf("%s finished files, want 1", got)
	}
	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.opened signer.signed document.completed document.sealed")
	const read = `SELECT concat_ws(' ', body->'actor'->>'kind', body->'data'->>'sha256', body->'data'->>'fingerprint', body->'data'->>'level') FROM document_event WHERE document_id = $1 AND type = 'document.sealed'`
	if got := d.text(read, doc.ID); got != "system "+hexSum("finished")+" a certificate B-B" {
		t.Errorf("event = %q", got)
	}
	d.wantIntact(doc.ID)
}

// Nothing stays if the file cannot be stored, or if the document has no turn for a file.
func TestPublish_Refused(t *testing.T) {
	d := newDesk(t, "ann")
	done, open := d.signed(), d.sent("ann")

	broken := errors.New("the disk is full")
	_, err := d.service.Publish(t.Context(), done.ID, Sealed{}, func(context.Context, queries.Querier) (string, error) { return "", broken })
	if !errors.Is(err, broken) {
		t.Errorf("error = %v, want the one of the storage", err)
	}
	if published, err := d.publish(open.ID); err == nil || published {
		t.Errorf("a document that is not completed: published = %t, %v", published, err)
	}
	if got := d.text(signedFiles); got != "0" || d.load(done.ID).FileID != "" {
		t.Errorf("%s finished files, want none", got)
	}
	if got := d.text(`SELECT count(*)::text FROM document_event WHERE type = 'document.sealed'`); got != "0" {
		t.Errorf("%s events, want none", got)
	}
}

// Whoever puts another file in the place of the sealed one, or takes it away, breaks the chain.
func TestChain_File(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.signed()
	wantBroken := func(step string, at int) {
		t.Helper()
		report, err := d.service.VerifyChain(t.Context(), user1.OrgID, doc.ID)
		if err != nil || report.OK || report.BrokenAt != at || report.Reason != ReasonFile {
			t.Errorf("%s: %+v, %v, want a break at %d with %q", step, report, err, at, ReasonFile)
		}
	}
	d.exec(`UPDATE document SET file_id = $2 WHERE id = $1`, doc.ID, d.page)
	wantBroken("a file without an event", 6)
	d.exec(`UPDATE document SET file_id = NULL WHERE id = $1`, doc.ID)
	d.wantIntact(doc.ID)

	d.seal(doc.ID)
	sealed := d.load(doc.ID).FileID
	d.wantIntact(doc.ID)
	d.exec(`UPDATE document SET file_id = $2 WHERE id = $1`, doc.ID, d.page)
	wantBroken("another file", 7)
	d.exec(`UPDATE document SET file_id = NULL WHERE id = $1`, doc.ID)
	wantBroken("no file", 7)
	d.exec(`UPDATE document SET file_id = $2 WHERE id = $1`, doc.ID, sealed)
	d.exec(`UPDATE file SET sha256 = sha256('forged') WHERE id = $1`, sealed)
	wantBroken("another hash of the file", 7)
}

func TestSealFailed(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.signed()
	ok(t, d.service.SealFailed(t.Context(), doc.ID, "timestamp_failed"))
	ok(t, d.service.SealFailed(t.Context(), doc.ID, "failed"))
	d.seal(doc.ID)
	ok(t, d.service.SealFailed(t.Context(), doc.ID, "failed")) // another job was faster

	d.wantEvents(doc.ID, "document.created document.sent signer.invited signer.opened signer.signed document.completed "+
		"document.seal_failed document.seal_failed document.sealed")
	if got := d.text(`SELECT body->>'data' FROM document_event WHERE document_id = $1 AND seq = 7`, doc.ID); got != `{"reason":"timestamp_failed"}` {
		t.Errorf("data = %s", got)
	}
	d.wantWebhooks(doc.ID, "document.created:1 document.sent:2 signer.opened:4 signer.signed:5 document.completed:6 document.sealed:9")
	d.wantIntact(doc.ID)
}

func TestSeal_Reseal(t *testing.T) {
	d := newDesk(t, "ann")
	open, doc := d.sent("ann"), d.signed()
	wantRefusal(t, d.service.Reseal(t.Context(), user1, open.ID), 409, webutil.CodeFileNotReady)
	wantRefusal(t, d.service.Reseal(t.Context(), user2, doc.ID), 404, webutil.CodeNotFound)

	before := d.rows(doc.ID)
	for _, status := range []string{"queued", "running"} {
		d.exec(`UPDATE job SET status = $2 WHERE kind = $1`, jobs.KindDocumentSeal, status)
		ok(t, d.service.Reseal(t.Context(), user1, doc.ID))
		if got := d.sealJobs(); got != doc.ID {
			t.Errorf("jobs for %q while one is %s, want no second one", got, status)
		}
	}
	d.exec(`UPDATE job SET status = 'dead' WHERE kind = $1`, jobs.KindDocumentSeal)
	for range 2 {
		ok(t, d.service.Reseal(t.Context(), user1, doc.ID))
		if got := d.sealJobs(); got != doc.ID+" "+doc.ID {
			t.Errorf("jobs for %q after the first is dead, want one more", got)
		}
	}
	if d.rows(doc.ID) != before {
		t.Error("the request has changed the document")
	}

	d.seal(doc.ID)
	wantRefusal(t, d.service.Reseal(t.Context(), user1, doc.ID), 409, webutil.CodeCompleted)
}

// Who asks again does not wait for the pause after a failure, and the worker has all its attempts again.
func TestSeal_ResealNow(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.signed()
	const job = `SELECT concat_ws(' ', status, attempts, date_trunc('hour', run_at - now() + interval '1 minute')) FROM job WHERE kind = $1`
	for _, step := range []struct{ change, want string }{
		{`status = 'queued', attempts = 6, run_at = now() + interval '24 hours'`, "queued 0 00:00:00"},
		{`status = 'queued', attempts = 0, run_at = now() - interval '3 hours'`, "queued 0 -02:00:00"}, // it keeps its turn
		{`status = 'running', attempts = 6, run_at = now() - interval '3 hours'`, "running 6 -02:00:00"},
	} {
		d.exec(`UPDATE job SET `+step.change+` WHERE kind = $1`, jobs.KindDocumentSeal)
		ok(t, d.service.Reseal(t.Context(), user1, doc.ID))
		if got := d.text(job, jobs.KindDocumentSeal); got != step.want {
			t.Errorf("%s: job = %q, want %q", step.change, got, step.want)
		}
	}
}

// A flood of downloads does not fill the memory: the next one waits, and is refused before its file is read.
func TestFinished_ManyDownloads(t *testing.T) {
	places, wait := downloads, downloadWait
	defer func() { downloads, downloadWait = places, wait }()
	downloads, downloadWait = make(chan struct{}, 1), 0
	downloads <- struct{}{}

	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Get("/", func(c fiber.Ctx) error { return Finished{fileID: "1", status: DocumentCompleted}.Serve(c, nil) })
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	if after := response.Header.Get("Retry-After"); response.StatusCode != http.StatusTooManyRequests || after != "60" {
		t.Errorf("answer = %d, Retry-After %q, want 429 and 60", response.StatusCode, after)
	}
}

// A storage that stops, before its answer or in the middle of the file, gives the place of the download back.
func TestFinished_StalledStorage(t *testing.T) {
	places, limit := downloads, readLimit
	defer func() { downloads, readLimit = places, limit }()
	downloads, readLimit = make(chan struct{}, 1), time.Second

	stall := make(chan int, 1) // after how many bytes the next answer stops
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent := 0
		select {
		case sent = <-stall:
		default: // the client tries again
		}
		if sent > 0 {
			w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
			w.Header().Set("Content-Length", "8")
			_, _ = w.Write([]byte("finished")[:sent])
			_ = http.NewResponseController(w).Flush()
		}
		if sent < 8 {
			select {
			case <-r.Context().Done():
			case <-t.Context().Done(): // the end of a test that has failed
			}
		}
	}))
	t.Cleanup(s3.Close)

	d := newDesk(t, "ann")
	settings := queries.NewSettingQueries(d.pool)
	_, err := settings.PatchGlobalSetting(t.Context(), "storage", map[string]any{"provider": "s3", "bucket": "acme", "endpoint": s3.URL}, "storage")
	ok(t, err)
	doc := d.signed()
	d.seal(doc.ID)
	d.exec(`UPDATE file SET backend = 's3' WHERE kind = 'signed'`)

	store, finished := files.New(d.pool, settings, t.TempDir(), time.Now), d.load(doc.ID).Finished()
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Get("/", func(c fiber.Ctx) error { return finished.Serve(c, store) })
	for _, step := range []struct{ sent, status int }{{0, 500}, {4, 500}, {8, 200}} {
		stall <- step.sent
		response, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil), fiber.TestConfig{Timeout: 20 * time.Second, FailOnTimeout: true})
		if err != nil {
			t.Fatalf("the storage stops after %d bytes: %v", step.sent, err)
		}
		if response.StatusCode != step.status || len(stall) != 0 {
			t.Fatalf("the storage stops after %d bytes: answer = %d, want %d from the storage", step.sent, response.StatusCode, step.status)
		}
	}
}

func TestReplay_SealedOnce(t *testing.T) {
	start := []string{EventDocumentCreated, EventDocumentSent, EventDocumentCompleted}
	for name, tc := range map[string]struct {
		events  []string
		refused bool // the last one
	}{
		"sealed":                 {append(start[:3:3], EventDocumentSealed), false},
		"sealed after a failure": {append(start[:3:3], EventDocumentSealFailed, EventDocumentSealed), false},
		"sealed twice":           {append(start[:3:3], EventDocumentSealed, EventDocumentSealed), true},
		"sealed before the end":  {append(start[:2:2], EventDocumentSealed), true},
		"failed before the end":  {append(start[:2:2], EventDocumentSealFailed), true},
	} {
		t.Run(name, func(t *testing.T) {
			s := state{signers: map[string]string{}}
			for i, event := range tc.events {
				if refused := !s.apply(event, ""); refused != (tc.refused && i == len(tc.events)-1) {
					t.Fatalf("%s: refused = %t", event, refused)
				}
			}
		})
	}
}

// "Your dashboard" without an address leads nowhere.
func TestSeal_MailToAuthorHasLink(t *testing.T) {
	d := newDesk(t, "ann")
	post := d.usePost()
	doc := d.signed()
	d.seal(doc.ID)

	d.wantText(post.one(testutil.User1.Email+finished), "https://app.example.com/documents/"+doc.ID)
}
