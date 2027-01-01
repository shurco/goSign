package sealing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/overlay"
	"github.com/shurco/firmisto/pkg/pdf/sign"
	"github.com/shurco/firmisto/pkg/pdf/verify"
)

const lastAttempt = 7

func (w *workshop) run(ctx context.Context, docID string, attempt int) (job jobs.Job, err error) {
	job = jobs.Job{ID: "job", Kind: jobs.KindDocumentSeal, Attempt: attempt}
	return job, w.sealer.Run(ctx, job, jobs.DocumentSeal{DocumentID: docID})
}

// Somebody can change a page and its row together. Only the form that was signed still knows the old one.
func TestSeal_PageChanged(t *testing.T) {
	for name, careful := range map[string]bool{"the bytes": false, "the bytes and the row": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorkshop(t)
			doc := w.contract()
			w.swapPage(doc.page, careful)

			job, err := w.run(t.Context(), doc.id, 1)
			if !errors.Is(err, errPageChanged) || !jobs.IsFinal(job, err) {
				t.Errorf("error = %v, want one for the changed page that ends the job", err)
			}
			if got := w.ends(doc.id); got != "document.seal_failed page_changed" {
				t.Errorf("events = %q", got)
			}
			w.wantStored(0, 1)
		})
	}
}

// The journal says why there is no file, once nobody tries any more.
func TestSeal_Failed(t *testing.T) {
	for name, tc := range map[string]struct {
		spoil     func(w *workshop, doc contract)
		reason    string
		permanent bool // else it needs the last attempt
	}{
		"broken journal": {func(w *workshop, doc contract) {
			w.exec(`UPDATE signer SET "values" = '{"name":"Eve"}' WHERE document_id = $1`, doc.id)
		}, "journal_broken", true},
		"expired key":     {func(w *workshop, _ contract) { w.clock = w.loadKey().NotAfter.AddDate(0, 0, 1) }, "signing_key_expired", true},
		"no time service": {func(w *workshop, _ contract) { w.useTSA("http://127.0.0.1:1") }, "timestamp_failed", false},
		"no page":         {func(w *workshop, _ contract) { w.ok(os.RemoveAll(w.dir)) }, "failed", false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkshop(t)
			doc := w.contract()
			tc.spoil(w, doc)

			want := ""
			for _, attempt := range []int{1, lastAttempt} {
				job, err := w.run(t.Context(), doc.id, attempt)
				if err == nil || jobs.IsFinal(job, err) != (tc.permanent || attempt == lastAttempt) {
					t.Fatalf("attempt %d: %v, final = %t", attempt, err, jobs.IsFinal(job, err))
				}
				if tc.permanent || attempt == lastAttempt {
					want = strings.TrimPrefix(want+", document.seal_failed "+tc.reason, ", ")
				}
				if got := w.ends(doc.id); got != want {
					t.Errorf("attempt %d: events = %q, want %q", attempt, got, want)
				}
			}
			if data := w.text(`SELECT string_agg(body->>'data', '') FROM document_event WHERE document_id = $1 AND type = 'document.seal_failed'`, doc.id); strings.Contains(data, "127.0.0.1") || strings.Contains(data, w.dir) {
				t.Errorf("data = %s, want no details", data)
			}
		})
	}
}

// A file can come after a failure, when somebody has repaired what was wrong.
func TestSeal_AfterFailure(t *testing.T) {
	w := newWorkshop(t)
	doc := w.contract()
	w.useTSA("http://127.0.0.1:1")
	if _, err := w.run(t.Context(), doc.id, lastAttempt); !errors.Is(err, sign.ErrTSA) {
		t.Fatalf("error = %v, want the one of the time service", err)
	}
	w.useTSA(testutil.NewTSA(t, nil))
	if _, err := w.run(t.Context(), doc.id, 1); err != nil {
		t.Fatal(err)
	}
	if got := w.ends(doc.id); got != "document.seal_failed timestamp_failed, document.sealed" {
		t.Errorf("events = %q", got)
	}
}

// A worker that stops gives the attempt back, so the last one is not over.
func TestSeal_WorkerStops(t *testing.T) {
	w := newWorkshop(t)
	doc := w.contract()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := w.run(ctx, doc.id, lastAttempt); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want that the work was cut off", err)
	}
	if got := w.ends(doc.id); got != "" {
		t.Errorf("events = %q, want none", got)
	}
}

// The handler has no chance to write why there is no file. The next look at the documents does it, once.
func TestSeal_LostJob(t *testing.T) {
	for name, lose := range map[string]func(w *workshop){
		"panic": func(w *workshop) {
			broken := *w.sealer
			broken.engine = nil // the first call of it panics
			jobs.Register(jobs.KindDocumentSeal, func(ctx context.Context, job jobs.Job) error {
				var payload jobs.DocumentSeal
				if err := json.Unmarshal(job.Payload, &payload); err != nil {
					return err
				}
				return broken.Run(ctx, job, payload)
			})
			w.exec(`UPDATE job SET attempts = $2 WHERE kind = $1 AND status = 'queued'`, jobs.KindDocumentSeal, lastAttempt-1)
			jobs.RunDue(w.t.Context(), w.pool, time.Now())
		},
		"killed worker": func(w *workshop) {
			w.exec(`UPDATE job SET status = 'running', attempts = $2, locked_until = now() - interval '1 second' WHERE kind = $1 AND status = 'queued'`,
				jobs.KindDocumentSeal, lastAttempt)
			const count = `SELECT count(*)::text FROM document_event`
			before := w.text(count)
			w.sealer.MarkLost(w.t.Context())
			if w.text(count) != before {
				w.t.Error("an event is written before the queue has given up the job")
			}
			_, err := queries.NewJobQueries(w.pool).KillLostJobs(w.t.Context(), lastAttempt, time.Now())
			w.ok(err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkshop(t)
			doc := w.contract()
			w.sealer.MarkLost(t.Context())
			if got := w.ends(doc.id); got != "" {
				t.Fatalf("events = %q while the job waits, want none", got)
			}

			want := "document.seal_failed failed"
			for range 2 { // the second time after somebody has asked again
				lose(w)
				if got := w.text(`SELECT string_agg(DISTINCT status, ' ') FROM job WHERE kind = $1`, jobs.KindDocumentSeal); got != "dead" {
					t.Fatalf("jobs = %s, want them dead", got)
				}
				for range 2 {
					w.sealer.MarkLost(t.Context())
					if got := w.ends(doc.id); got != want {
						t.Fatalf("events = %q, want %q", got, want)
					}
				}
				w.ok(w.documents.Reseal(t.Context(), owner, doc.id))
				w.sealer.MarkLost(t.Context())
				if got := w.ends(doc.id); got != want {
					t.Errorf("events = %q while the new job waits, want %q", got, want)
				}
				want += ", document.seal_failed failed"
			}

			w.seal(doc.id)
			w.exec(`DELETE FROM job`)
			w.sealer.MarkLost(t.Context())
			if got := w.ends(doc.id); !strings.HasSuffix(got, "failed, document.sealed") {
				t.Errorf("events = %q, want nothing after the seal", got)
			}
		})
	}
}

func TestExplain(t *testing.T) {
	for _, tc := range []struct {
		err       error
		reason    string
		permanent bool
	}{
		{signing.ErrJournalBroken, "journal_broken", true}, {errPageChanged, "page_changed", true}, {ErrKeyExpired, "signing_key_expired", true},
		{engine.ErrTooLarge, "too_large", true}, {engine.ErrTooManyPages, "too_large", true}, {overlay.ErrNoRoom, "failed", true},
		{verify.ErrTooLarge, "too_large", true},
		{sign.ErrTSA, "timestamp_failed", false}, {engine.ErrTimeout, "failed", false}, {context.DeadlineExceeded, "failed", false},
	} {
		if reason, permanent := explain(fmt.Errorf("a step: %w", tc.err)); reason != tc.reason || permanent != tc.permanent {
			t.Errorf("%v: %q, permanent = %t, want %q, %t", tc.err, reason, permanent, tc.reason, tc.permanent)
		}
	}
}
